package dev.mygo

import android.content.Context
import android.content.Intent
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import androidx.core.content.FileProvider
import androidx.lifecycle.Lifecycle
import org.json.JSONObject
import java.io.File
import java.security.MessageDigest

internal object DeskInstaller {
    private fun error(zh: String, en: String) = PluginFailure("Install", caption(zh, en))

    fun permission(reply: PluginReply) {
        val activity = PluginHost.activity as? MyGoActivity
        if (activity == null || !activity.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) {
            reply.failure(error("请回到前台重新检查更新", "Open the app to check for updates"))
            return
        }
        if (activity.packageManager.canRequestPackageInstalls()) {
            reply.success(null)
            return
        }
        try {
            activity.startActivity(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:" + activity.packageName)))
        } catch (_: Exception) {
            reply.failure(error("请检查系统是否允许安装企业应用", "Check device policy for enterprise apps"))
            return
        }
        reply.failure(error("请允许千寻客服安装应用，再返回检查更新", "Allow installation from Qianxun Desk, then check again"))
    }

    @Suppress("DEPRECATION")
    private fun fingerprint(info: PackageInfo): String {
        val signatures = if (Build.VERSION.SDK_INT >= 28) {
            info.signingInfo?.apkContentsSigners
        } else info.signatures
        val cert = requireNotNull(signatures?.singleOrNull())
        return hex(MessageDigest.getInstance("SHA-256").digest(cert.toByteArray()))
    }

    private fun hex(value: ByteArray) = value.joinToString("") { "%02x".format(it) }

    @Suppress("DEPRECATION")
    private fun version(info: PackageInfo): Long =
        if (Build.VERSION.SDK_INT >= 28) info.longVersionCode else info.versionCode.toLong()

    // Run package parsing and digest verification off the UI thread.
    @Suppress("DEPRECATION")
    fun verifyAndOpen(context: Context, details: JSONObject, reply: PluginReply) {
        val file = File(context.cacheDir, "desk-update.apk")
        try {
            val manager = context.packageManager
            val flags = if (Build.VERSION.SDK_INT >= 28) PackageManager.GET_SIGNING_CERTIFICATES else PackageManager.GET_SIGNATURES
            val current = manager.getPackageInfo(context.packageName, flags)
            check(file.isFile && file.length() == details.getLong("size"))
            val hash = MessageDigest.getInstance("SHA-256")
            file.inputStream().buffered().use { input ->
                val buf = ByteArray(65536)
                while (true) {
                    val n = input.read(buf)
                    if (n < 0) break
                    hash.update(buf, 0, n)
                }
            }
            check(hex(hash.digest()) == details.getString("sha256"))
            val update = requireNotNull(manager.getPackageArchiveInfo(file.absolutePath, flags))
            check(update.packageName == context.packageName && update.versionName == details.getString("version"))
            check(version(update) == details.getLong("code") && version(update) > version(current))
            val signer = fingerprint(current)
            check(signer == details.getString("signer") && fingerprint(update) == signer)
            val uri = FileProvider.getUriForFile(context, context.packageName + ".mygo.files", file)
            Handler(Looper.getMainLooper()).post {
                try {
                    val activity = PluginHost.activity as? MyGoActivity
                    check(activity != null && activity.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED))
                    check(activity.packageManager.canRequestPackageInstalls())
                    val intent = Intent(Intent.ACTION_INSTALL_PACKAGE).setData(uri)
                        .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                    activity.startActivity(intent)
                    reply.success(null)
                } catch (_: Exception) {
                    reply.failure(error("请回到前台并确认系统允许安装应用", "Open the app and check installation permission"))
                }
            }
        } catch (_: Exception) {
            file.delete()
            reply.failure(error("安装包签名或版本校验失败", "The package signature or version could not be verified"))
        }
    }
}
