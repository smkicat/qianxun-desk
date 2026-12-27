package dev.mygo

import android.app.ActivityManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.provider.Settings
import android.widget.Toast
import java.util.Locale

internal fun caption(zh: String, en: String) = if (Locale.getDefault().language == "zh") zh else en

// This service runs in the MyGo process. The Go session owns the only customer
// socket. A lost process cannot resume a shift without the user's confirmation.
class DutyService : Service() {
    companion object {
        const val PLUGIN = "qianxunduty"
        private const val STATUS = "qx.duty"
        private const val MESSAGES = "qx.incoming"
        private const val QUIET = "qx.silent"
        private const val STATUS_ID = 100
        private const val CHAT_ID = 101
        private const val END = "com.qianxunjuhe.desk.END_MOBILE_SHIFT"
        private const val TAG = "qx.notice."
        private var current: DutyService? = null
        private var pending: PluginReply? = null
        private var connected = false

        private fun manager(c: Context) = c.getSystemService(NotificationManager::class.java)!!

        private fun channels(c: Context) {
            val status = NotificationChannel(STATUS, caption("手机值班状态", "Mobile shift"), NotificationManager.IMPORTANCE_LOW)
            status.setShowBadge(false)
            status.setSound(null, null)
            val incoming = NotificationChannel(MESSAGES, caption("客户消息", "Customer messages"), NotificationManager.IMPORTANCE_HIGH)
            val quiet = NotificationChannel(QUIET, caption("静默消息", "Quiet updates"), NotificationManager.IMPORTANCE_LOW)
            quiet.setSound(null, null)
            manager(c).createNotificationChannels(listOf(status, incoming, quiet))
        }

        fun canNotify(c: Context, requireStatus: Boolean): Boolean {
            val nm = manager(c)
            return nm.areNotificationsEnabled() &&
                nm.getNotificationChannel(MESSAGES)?.importance != NotificationManager.IMPORTANCE_NONE &&
                (!requireStatus || nm.getNotificationChannel(STATUS)?.importance != NotificationManager.IMPORTANCE_NONE)
        }

        fun begin(context: Context, reply: PluginReply) {
            if (current != null) {
                reply.success(null)
                return
            }
            if (pending != null) {
                reply.failure(PluginFailure("Starting", caption("正在开启手机提醒", "Mobile alerts are starting")))
                return
            }
            pending = reply
            try {
                channels(context)
                context.startForegroundService(Intent(context, DutyService::class.java))
            } catch (_: Exception) {
                failStart()
            }
        }

        private fun failStart() {
            val reply = pending
            pending = null
            reply?.failure(PluginFailure("Denied", caption("请回到应用前台，允许通知后重试", "Open the app and allow notifications before retrying")))
        }

        fun end(context: Context, userAction: Boolean) {
            val running = current
            val wasRunning = running != null || pending != null
            current = null
            connected = false
            failStart()
            if (running != null) {
                running.stopForeground(STOP_FOREGROUND_REMOVE)
                running.stopSelf()
            }
            clearAlerts(context)
            if (userAction && wasRunning) PluginHost.emit(PLUGIN, "stopped")
        }

        fun update(online: Boolean) {
            if (connected == online) return
            connected = online
            val service = current ?: return
            if (!canNotify(service, true)) {
                end(service, true)
                return
            }
            manager(service).notify(STATUS_ID, service.statusNote())
        }

        fun resume(context: Context) {
            if (current != null && !canNotify(context, true)) end(context, true)
        }

        fun dismiss(context: Context, key: String) {
            manager(context).cancel(TAG + key, CHAT_ID)
        }

        fun clearAlerts(context: Context) {
            val nm = manager(context)
            for (note in nm.activeNotifications) {
                if (note.id == CHAT_ID && note.tag?.startsWith(TAG) == true) nm.cancel(note.tag, note.id)
            }
        }

        private fun open(context: Context, key: String): PendingIntent {
            val intent = Intent(context, MyGoActivity::class.java)
                .setAction("com.qianxunjuhe.desk.OPEN." + key)
                .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            if (key.isNotEmpty()) intent.putExtra("mygo.notification", key)
            return PendingIntent.getActivity(context, 0, intent, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
        }

        fun notifyChat(c: Context, key: String, sound: Boolean, kind: String = "", test: Boolean = false) {
            if (!test && current == null) return
            val nm = manager(c)
            if (nm.getNotificationChannel(MESSAGES) == null) channels(c)
            if (!canNotify(c, false)) {
                resume(c)
                return
            }
            val text = when {
                test -> caption("这是一条试听通知", "Test notification")
                kind == "new" -> caption("有新的客户咨询，点击接待", "New consultation. Tap to respond.")
                kind == "supervisor" -> caption("有咨询需要主管关注", "A consultation needs a supervisor.")
                kind == "timeout" -> caption("有客户正在等待回复", "A customer is waiting for a reply.")
                else -> caption("有新的客户消息，点击查看", "New customer message. Tap to view.")
            }
            val note = Notification.Builder(c, if (sound) MESSAGES else QUIET)
                .setSmallIcon(c.applicationInfo.icon)
                .setContentTitle(caption("千寻客服", "Qianxun Desk"))
                .setContentText(text)
                .setCategory(Notification.CATEGORY_MESSAGE)
                .setVisibility(Notification.VISIBILITY_PRIVATE)
                .setAutoCancel(true)
                .setContentIntent(open(c, key))
            if (test) note.setTimeoutAfter(6000)
            nm.notify(TAG + key, CHAT_ID, note.build())
        }

        fun permissionHint(c: Context) {
            Toast.makeText(c, caption("请在系统通知设置中允许客户消息", "Allow customer messages in notification settings"), Toast.LENGTH_LONG).show()
        }

        fun showBatterySettings(c: Context) {
            val restricted = Build.VERSION.SDK_INT >= 28 && c.getSystemService(ActivityManager::class.java)?.isBackgroundRestricted == true
            val ignore = c.getSystemService(PowerManager::class.java)?.isIgnoringBatteryOptimizations(c.packageName) == true
            val tip = when {
                restricted -> caption("后台运行受限，请在应用电池设置中允许后台运行", "Background activity is restricted. Check the app's battery settings.")
                ignore -> caption("已允许后台耗电，请同时检查厂商的后台限制", "Battery use is allowed. Check the device's background policy too.")
                else -> caption("长时间锁屏可能延迟提醒。值班需要时，可为千寻客服放宽电池限制。", "Alerts can be delayed on a locked phone. Review battery optimization for Qianxun Desk.")
            }
            Toast.makeText(c, tip, Toast.LENGTH_LONG).show()
            val screen = Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            c.startActivity(screen)
        }
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun statusNote(): Notification {
        val stopIntent = Intent(this, DutyService::class.java).setAction(END)
        val stop = PendingIntent.getService(this, 0, stopIntent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val text = if (connected) caption("在线，正在接收客服消息", "Online and receiving customer messages")
            else caption("连接中断或正在重连，提醒可能延迟", "Reconnecting. Messages may be delayed.")
        return Notification.Builder(this, STATUS)
            .setSmallIcon(applicationInfo.icon)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setShowWhen(false)
            .setContentTitle(caption("千寻客服 · 手机值班", "Qianxun Desk · Mobile shift"))
            .setContentText(text)
            .setContentIntent(open(this, ""))
            .setCategory(Notification.CATEGORY_SERVICE)
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .addAction(Notification.Action.Builder(null, caption("停止本机提醒", "Stop mobile alerts"), stop).build())
            .build()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == END) {
            end(this, true)
            stopSelf()
            return START_NOT_STICKY
        }
        val reply = pending
        if (reply == null) {
            if (current == null) stopSelf()
            return START_NOT_STICKY
        }
        try {
            check(canNotify(this, true))
            if (Build.VERSION.SDK_INT >= 34) {
                startForeground(STATUS_ID, statusNote(), ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
            } else {
                startForeground(STATUS_ID, statusNote())
            }
            current = this
            pending = null
            reply.success(null)
        } catch (_: Exception) {
            failStart()
            stopSelf()
        }
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        if (current === this) end(this, true)
        super.onDestroy()
    }
}
