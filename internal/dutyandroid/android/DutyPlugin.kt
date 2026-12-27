package dev.mygo

import android.Manifest
import android.app.NotificationManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.widget.Toast
import org.json.JSONObject
import java.util.concurrent.Executors

class DutyPlugin : MyGoPlugin {
    private var generation = 0
    private val credentials = Executors.newSingleThreadExecutor()

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        val c = PluginHost.context
        when (method) {
            "permitInstall" -> {
                DeskInstaller.permission(reply)
                return
            }
            "install" -> {
                Thread({ DeskInstaller.verifyAndOpen(c, args, reply) }, "desk-apk-check").start()
                return
            }
            "load", "save", "clear" -> {
                if (method == "clear") {
                    generation++
                    DutyService.end(c, false)
                }
                // AndroidKeyStore may perform IPC or hardware operations.
                credentials.execute {
                    try {
                        when (method) {
                            "load" -> reply.success(SessionVault.load(c))
                            "save" -> {
                                SessionVault.save(c, args.getString("token"))
                                reply.success(null)
                            }
                            "clear" -> {
                                SessionVault.clear(c)
                                reply.success(null)
                            }
                        }
                    } catch (_: Exception) {
                        reply.failure(PluginFailure("Keystore", caption("无法访问安全登录存储，请重新登录", "Secure session storage is unavailable. Sign in again.")))
                    }
                }
                return
            }
            "start", "test" -> {
                val a = PluginHost.activity as? MyGoActivity
                if (a == null || a.isFinishing || a.isDestroyed || !a.lifecycle.currentState.isAtLeast(androidx.lifecycle.Lifecycle.State.RESUMED)) {
                    reply.failure(PluginFailure("Foreground", caption("请在应用前台开启手机提醒", "Start mobile alerts while the app is open")))
                    return
                }
                val request = generation
                val perform = { allowed: Boolean ->
                    when {
                        request != generation -> reply.failure(PluginFailure("Cancelled", caption("已取消", "Cancelled")))
                        !allowed || !DutyService.canNotify(c, method == "start") -> {
                            DutyService.permissionHint(c)
                            reply.failure(PluginFailure("Notifications", caption("请允许系统和客户消息通知", "Allow notifications and the customer messages channel")))
                        }
                        method == "test" -> {
                            DutyService.notifyChat(c, "", true, test = true)
                            val channel = c.getSystemService(NotificationManager::class.java)?.getNotificationChannel("qx.incoming")
                            if (channel != null && (channel.sound == null || channel.importance < NotificationManager.IMPORTANCE_DEFAULT)) {
                                Toast.makeText(c, caption("客户消息已静音，请在通知设置中打开声音", "Enable sound in notification settings"), Toast.LENGTH_LONG).show()
                            }
                            reply.success(null)
                        }
                        else -> DutyService.begin(c, reply)
                    }
                }
                if (Build.VERSION.SDK_INT >= 33) {
                    PluginHost.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), perform)
                } else perform(true)
                return
            }
            "stop" -> {
                generation++
                DutyService.end(c, false)
            }
            "register" -> DutyService.clearAlerts(c)
            "resume" -> DutyService.resume(c)
            "minimize" -> PluginHost.activity?.moveTaskToBack(true)
            "update" -> DutyService.update(args.getBoolean("connected"))
            "notify" -> DutyService.notifyChat(c, args.getString("key"), args.getBoolean("sound"), args.optString("kind"))
            "dismiss" -> DutyService.dismiss(c, args.getString("key"))
            "settings", "battery" -> openSettings(c, method == "battery")
            else -> {
                reply.failure(PluginFailure("Unknown"))
                return
            }
        }
        reply.success(null)
    }

    private fun openSettings(c: Context, battery: Boolean) {
        try {
            if (battery) {
                DutyService.showBatterySettings(c)
            } else {
                c.startActivity(Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                    .putExtra(Settings.EXTRA_APP_PACKAGE, c.packageName)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            }
        } catch (_: Exception) {
            val details = Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + c.packageName))
            try {
                c.startActivity(details.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            } catch (_: Exception) {
                Toast.makeText(c, caption("请前往系统设置中的应用管理", "Open the app's settings on this device"), Toast.LENGTH_LONG).show()
            }
        }
    }
}
