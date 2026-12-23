package com.mediadrop.app

import android.Manifest
import android.content.ClipboardManager
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.media.MediaScannerConnection
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.provider.MediaStore
import android.view.View
import android.widget.TextView
import android.widget.Toast
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.lifecycle.lifecycleScope
import com.google.android.material.button.MaterialButton
import com.google.android.material.button.MaterialButtonToggleGroup
import com.google.android.material.card.MaterialCardView
import com.google.android.material.chip.Chip
import com.google.android.material.chip.ChipGroup
import com.google.android.material.progressindicator.LinearProgressIndicator
import com.google.android.material.textfield.TextInputEditText
import com.yausername.ffmpeg.FFmpeg
import com.yausername.youtubedl_android.YoutubeDL
import com.yausername.youtubedl_android.YoutubeDLRequest
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.util.UUID

class MainActivity : AppCompatActivity() {

    private lateinit var tvEngineStatus: TextView
    private lateinit var btnUpdateEngine: MaterialButton
    private lateinit var etUrl: TextInputEditText
    private lateinit var btnPaste: MaterialButton
    private lateinit var toggleFormat: MaterialButtonToggleGroup
    private lateinit var tvQualityLabel: TextView
    private lateinit var chipGroupQuality: ChipGroup
    private lateinit var btnDownload: MaterialButton
    private lateinit var btnCancel: MaterialButton

    private lateinit var cardStatus: MaterialCardView
    private lateinit var tvStatusTitle: TextView
    private lateinit var tvStatusDetail: TextView
    private lateinit var progressBar: LinearProgressIndicator
    private lateinit var btnOpenFile: MaterialButton

    private var engineReady = false
    private var selectedFormat = "mp4"
    private var selectedQuality = "best"
    private var activeProcessId: String? = null
    private var activeJob: Job? = null
    private var lastSavedUri: Uri? = null
    private var lastSavedMime: String = "video/mp4"

    private val mp4Options = listOf(
        "best" to "最佳畫質",
        "1080" to "1080p",
        "720" to "720p",
        "480" to "480p",
    )

    private val mp3Options = listOf(
        "320" to "320 kbps",
        "192" to "192 kbps (推薦)",
        "128" to "128 kbps",
    )

    private val legacyStoragePermLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { granted ->
        if (granted) {
            startDownload()
        } else {
            Toast.makeText(this, "需要儲存權限才能把檔案存到下載資料夾", Toast.LENGTH_LONG).show()
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_main)

        bindViews()
        setupFormatControls()
        initEngine()
        handleIncomingIntent(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleIncomingIntent(intent)
    }

    private fun bindViews() {
        tvEngineStatus = findViewById(R.id.tvEngineStatus)
        btnUpdateEngine = findViewById(R.id.btnUpdateEngine)
        etUrl = findViewById(R.id.etUrl)
        btnPaste = findViewById(R.id.btnPaste)
        toggleFormat = findViewById(R.id.toggleFormat)
        tvQualityLabel = findViewById(R.id.tvQualityLabel)
        chipGroupQuality = findViewById(R.id.chipGroupQuality)
        btnDownload = findViewById(R.id.btnDownload)
        btnCancel = findViewById(R.id.btnCancel)

        cardStatus = findViewById(R.id.cardStatus)
        tvStatusTitle = findViewById(R.id.tvStatusTitle)
        tvStatusDetail = findViewById(R.id.tvStatusDetail)
        progressBar = findViewById(R.id.progressBar)
        btnOpenFile = findViewById(R.id.btnOpenFile)

        btnDownload.isEnabled = false
        btnUpdateEngine.isEnabled = false

        btnPaste.setOnClickListener { pasteFromClipboard() }
        btnDownload.setOnClickListener { checkPermissionAndDownload() }
        btnCancel.setOnClickListener { cancelActiveDownload() }
        btnUpdateEngine.setOnClickListener { updateYoutubeDLEngine() }
        btnOpenFile.setOnClickListener { openLastSavedFile() }
    }

    private fun setupFormatControls() {
        renderQualityChips()
        toggleFormat.addOnButtonCheckedListener { _, checkedId, isChecked ->
            if (!isChecked) return@addOnButtonCheckedListener
            selectedFormat = if (checkedId == R.id.btnFormatMp3) "mp3" else "mp4"
            selectedQuality = if (selectedFormat == "mp3") "192" else "best"
            renderQualityChips()
            btnDownload.text = if (selectedFormat == "mp3") "開始下載 MP3" else "開始下載 MP4"
        }
    }

    private fun renderQualityChips() {
        val options = if (selectedFormat == "mp3") mp3Options else mp4Options
        tvQualityLabel.text = if (selectedFormat == "mp3") "音訊位元率 (MP3)" else "影片畫質 (MP4)"

        chipGroupQuality.removeAllViews()
        options.forEach { (value, label) ->
            val chip = Chip(this).apply {
                id = View.generateViewId()
                text = label
                isCheckable = true
                isChecked = (value == selectedQuality)
                setOnClickListener { selectedQuality = value }
            }
            chipGroupQuality.addView(chip)
        }
    }

    private fun initEngine() {
        lifecycleScope.launch {
            tvEngineStatus.text = "正在初始化內建 yt-dlp 與 ffmpeg（首次啟動約需數秒）..."
            try {
                withContext(Dispatchers.IO) {
                    YoutubeDL.getInstance().init(application)
                    FFmpeg.getInstance().init(application)
                }
                engineReady = true
                btnDownload.isEnabled = true
                btnUpdateEngine.isEnabled = true
                val ver = runCatching { YoutubeDL.getInstance().version(applicationContext) }.getOrNull()
                tvEngineStatus.text = if (!ver.isNullOrBlank()) {
                    "● 獨立引擎就緒 · yt-dlp $ver · ffmpeg 內建"
                } else {
                    "● 獨立引擎就緒 · yt-dlp + ffmpeg 內建"
                }
                tvEngineStatus.setTextColor(ContextCompat.getColor(this@MainActivity, R.color.success))
            } catch (e: Exception) {
                tvEngineStatus.text = "初始化失敗：${e.localizedMessage ?: e.javaClass.simpleName}"
                tvEngineStatus.setTextColor(ContextCompat.getColor(this@MainActivity, R.color.danger))
            }
        }
    }

    private fun updateYoutubeDLEngine() {
        if (!engineReady || activeJob?.isActive == true) return
        btnUpdateEngine.isEnabled = false
        btnUpdateEngine.text = "更新中..."
        lifecycleScope.launch {
            try {
                val status = withContext(Dispatchers.IO) {
                    YoutubeDL.getInstance().updateYoutubeDL(
                        applicationContext,
                        YoutubeDL.UpdateChannel.STABLE
                    )
                }
                val ver = runCatching { YoutubeDL.getInstance().version(applicationContext) }.getOrNull()
                val msg = when (status) {
                    YoutubeDL.UpdateStatus.DONE -> "引擎已更新至最新版本 ${ver ?: ""}".trim()
                    YoutubeDL.UpdateStatus.ALREADY_UP_TO_DATE -> "目前已是最新版本 ${ver ?: ""}".trim()
                    else -> "更新檢查完成"
                }
                tvEngineStatus.text = "● 獨立引擎就緒 · yt-dlp ${ver ?: ""} · ffmpeg 內建"
                Toast.makeText(this@MainActivity, msg, Toast.LENGTH_SHORT).show()
            } catch (e: Exception) {
                Toast.makeText(this@MainActivity, "更新失敗：${e.localizedMessage}", Toast.LENGTH_LONG).show()
            } finally {
                btnUpdateEngine.isEnabled = true
                btnUpdateEngine.text = "更新引擎"
            }
        }
    }

    private fun handleIncomingIntent(intent: Intent?) {
        if (intent?.action == Intent.ACTION_SEND && intent.type == "text/plain") {
            val sharedText = intent.getStringExtra(Intent.EXTRA_TEXT) ?: return
            val extracted = extractUrl(sharedText)
            if (extracted.isNotBlank()) {
                etUrl.setText(extracted)
                Toast.makeText(this, "已填入分享連結，選擇格式後即可下載", Toast.LENGTH_SHORT).show()
            }
        }
    }

    private fun pasteFromClipboard() {
        val cm = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
        val clip = cm.primaryClip
        if (clip != null && clip.itemCount > 0) {
            val raw = clip.getItemAt(0).coerceToText(this)?.toString().orEmpty()
            val extracted = extractUrl(raw)
            if (extracted.isNotBlank()) {
                etUrl.setText(extracted)
            } else {
                Toast.makeText(this, "剪貼簿裡沒有可用的網址", Toast.LENGTH_SHORT).show()
            }
        } else {
            Toast.makeText(this, "剪貼簿是空的", Toast.LENGTH_SHORT).show()
        }
    }

    private fun extractUrl(raw: String): String {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return ""
        val regex = Regex("https?://\\S+", RegexOption.IGNORE_CASE)
        val match = regex.find(trimmed)?.value ?: trimmed
        return match.trimEnd('.', ',', ')', ';', '!', '?', '。', '，', '！', '？', '】', '」', '》', '）')
    }

    private fun checkPermissionAndDownload() {
        if (Build.VERSION.SDK_INT <= Build.VERSION_CODES.P) {
            val granted = ContextCompat.checkSelfPermission(
                this,
                Manifest.permission.WRITE_EXTERNAL_STORAGE
            ) == PackageManager.PERMISSION_GRANTED
            if (!granted) {
                legacyStoragePermLauncher.launch(Manifest.permission.WRITE_EXTERNAL_STORAGE)
                return
            }
        }
        startDownload()
    }

    private fun startDownload() {
        if (!engineReady) {
            Toast.makeText(this, "引擎還在初始化，請稍候兩秒再試", Toast.LENGTH_SHORT).show()
            return
        }

        val url = extractUrl(etUrl.text?.toString().orEmpty())
        if (!url.startsWith("http://") && !url.startsWith("https://")) {
            Toast.makeText(this, "請輸入有效的 http:// 或 https:// 影片連結", Toast.LENGTH_SHORT).show()
            return
        }
        etUrl.setText(url)

        val format = selectedFormat
        val quality = selectedQuality
        val processId = "dl_${UUID.randomUUID().toString().take(8)}"
        activeProcessId = processId

        setDownloadingUi(true)
        cardStatus.visibility = View.VISIBLE
        btnOpenFile.visibility = View.GONE
        lastSavedUri = null
        tvStatusTitle.text = "正在解析並下載..."
        tvStatusDetail.text = if (format == "mp3") "模式：MP3 音訊 ($quality kbps)" else "模式：MP4 影片 ($quality)"
        progressBar.isIndeterminate = true

        activeJob = lifecycleScope.launch {
            val workDir = File(getExternalFilesDir(null) ?: filesDir, "work/$processId")
            workDir.mkdirs()

            try {
                val request = YoutubeDLRequest(url).apply {
                    addOption("--no-playlist")
                    addOption("-o", "${workDir.absolutePath}/%(title).90s.%(ext)s")
                    if (format == "mp3") {
                        addOption("-f", "bestaudio/best")
                        addOption("-x")
                        addOption("--audio-format", "mp3")
                        addOption("--audio-quality", "${quality}K")
                        addOption("--add-metadata")
                    } else {
                        val fmtExpr = if (quality.all { it.isDigit() }) {
                            "bestvideo[height<=$quality][ext=mp4]+bestaudio[ext=m4a]/bestvideo[height<=$quality]+bestaudio/best[height<=$quality]/best"
                        } else {
                            "bestvideo[ext=mp4]+bestaudio[ext=m4a]/bestvideo+bestaudio/best"
                        }
                        addOption("-f", fmtExpr)
                        addOption("-S", "res,ext:mp4:m4a,vcodec:h264")
                        addOption("--merge-output-format", "mp4")
                    }
                }

                withContext(Dispatchers.IO) {
                    YoutubeDL.getInstance().execute(request, processId) { progress, etaInSeconds, line ->
                        runOnUiThread {
                            if (progress >= 0f) {
                                progressBar.isIndeterminate = false
                                progressBar.progress = progress.toInt().coerceIn(0, 100)
                                val etaText = if (etaInSeconds > 0) " · 剩餘 ${etaInSeconds} 秒" else ""
                                tvStatusTitle.text = "下載中 ${"%.1f".format(progress)}%$etaText"
                            } else if (line.contains("ExtractAudio", ignoreCase = true) ||
                                line.contains("Merger", ignoreCase = true) ||
                                line.contains("ffmpeg", ignoreCase = true)
                            ) {
                                progressBar.isIndeterminate = true
                                tvStatusTitle.text = if (format == "mp3") "正在轉換為 MP3..." else "正在合併為 MP4..."
                            }
                            if (line.isNotBlank()) {
                                tvStatusDetail.text = line.trim().take(120)
                            }
                        }
                    }
                }

                // Locate final output file in workDir
                val outputFile = workDir.listFiles()
                    ?.filter { it.isFile && !it.name.endsWith(".part") && !it.name.endsWith(".ytdl") }
                    ?.sortedByDescending { it.lastModified() }
                    ?.firstOrNull()
                    ?: throw IllegalStateException("找不到下載完成的輸出檔案")

                tvStatusTitle.text = "正在儲存至手機「下載 / MediaDrop」..."
                progressBar.isIndeterminate = true

                val mimeType = if (outputFile.extension.equals("mp3", ignoreCase = true)) {
                    "audio/mpeg"
                } else {
                    "video/mp4"
                }

                val savedUri = withContext(Dispatchers.IO) {
                    exportToPublicDownloads(outputFile, mimeType)
                }

                lastSavedUri = savedUri
                lastSavedMime = mimeType
                progressBar.isIndeterminate = false
                progressBar.progress = 100
                tvStatusTitle.text = "下載完成！"
                val sizeMb = outputFile.length() / (1024.0 * 1024.0)
                tvStatusDetail.text = "已存入 下載/MediaDrop/${outputFile.name} (${"%.2f".format(sizeMb)} MB)"
                btnOpenFile.visibility = if (savedUri != null) View.VISIBLE else View.GONE
            } catch (e: Exception) {
                val msg = e.localizedMessage ?: "未知錯誤"
                val friendly = when {
                    msg.contains("drm", ignoreCase = true) -> "此影片受 DRM 加密保護，無法下載。"
                    msg.contains("canceled", ignoreCase = true) || msg.contains("destroyed", ignoreCase = true) -> "已取消下載。"
                    else -> "下載失敗：${msg.take(220)}"
                }
                progressBar.isIndeterminate = false
                tvStatusTitle.text = "無法完成下載"
                tvStatusDetail.text = friendly
            } finally {
                workDir.deleteRecursively()
                activeProcessId = null
                setDownloadingUi(false)
            }
        }
    }

    private fun exportToPublicDownloads(source: File, mimeType: String): Uri? {
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val values = ContentValues().apply {
                put(MediaStore.Downloads.DISPLAY_NAME, source.name)
                put(MediaStore.Downloads.MIME_TYPE, mimeType)
                put(MediaStore.Downloads.RELATIVE_PATH, "${Environment.DIRECTORY_DOWNLOADS}/MediaDrop")
                put(MediaStore.Downloads.IS_PENDING, 1)
            }
            val resolver = contentResolver
            val uri = resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
                ?: throw IllegalStateException("無法建立公開下載檔案")

            resolver.openOutputStream(uri)?.use { out ->
                FileInputStream(source).use { input ->
                    input.copyTo(out, bufferSize = 64 * 1024)
                }
            } ?: throw IllegalStateException("無法寫入目標檔案")

            values.clear()
            values.put(MediaStore.Downloads.IS_PENDING, 0)
            resolver.update(uri, values, null, null)
            uri
        } else {
            @Suppress("DEPRECATION")
            val downloadsDir = File(
                Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS),
                "MediaDrop"
            )
            downloadsDir.mkdirs()
            var dest = File(downloadsDir, source.name)
            var counter = 1
            while (dest.exists()) {
                dest = File(downloadsDir, "${source.nameWithoutExtension}_$counter.${source.extension}")
                counter++
            }
            FileInputStream(source).use { input ->
                FileOutputStream(dest).use { out ->
                    input.copyTo(out, bufferSize = 64 * 1024)
                }
            }
            MediaScannerConnection.scanFile(this, arrayOf(dest.absolutePath), arrayOf(mimeType), null)
            Uri.fromFile(dest)
        }
    }

    private fun cancelActiveDownload() {
        val pid = activeProcessId
        if (pid != null) {
            YoutubeDL.getInstance().destroyProcessById(pid)
        }
        activeJob?.cancel()
    }

    private fun openLastSavedFile() {
        val uri = lastSavedUri ?: return
        try {
            val viewIntent = Intent(Intent.ACTION_VIEW).apply {
                setDataAndType(uri, lastSavedMime)
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            }
            startActivity(Intent.createChooser(viewIntent, "選擇播放器開啟"))
        } catch (e: Exception) {
            Toast.makeText(this, "請至手機「檔案 → 下載 → MediaDrop」開啟檔案", Toast.LENGTH_LONG).show()
        }
    }

    private fun setDownloadingUi(downloading: Boolean) {
        btnDownload.isEnabled = !downloading && engineReady
        btnUpdateEngine.isEnabled = !downloading && engineReady
        btnPaste.isEnabled = !downloading
        toggleFormat.isEnabled = !downloading
        btnCancel.visibility = if (downloading) View.VISIBLE else View.GONE
    }
}
