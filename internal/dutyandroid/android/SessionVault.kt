package dev.mygo

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.AtomicFile
import java.io.File
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

// All access runs on DutyPlugin's single credential worker. Never keep a token
// in SharedPreferences, backup data, logs or intents.
internal object SessionVault {
    private const val ALIAS = "qx.desk.session.v1"
    private const val KEYSTORE = "AndroidKeyStore"
    private const val TRANSFORM = "AES/GCM/NoPadding"
    private const val IV_SIZE = 12
    private const val TAG_BITS = 128

    private fun file(c: Context) = AtomicFile(File(c.noBackupFilesDir, "session.v1"))
    private fun store() = KeyStore.getInstance(KEYSTORE).apply { load(null) }

    private fun createKey(): SecretKey {
        val purposes = KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT
        val spec = KeyGenParameterSpec.Builder(ALIAS, purposes)
            .setKeySize(256)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE)
            .apply { init(spec) }.generateKey()
    }

    fun save(c: Context, value: String) {
        require(value.isNotBlank())
        val key = store().getKey(ALIAS, null) as? SecretKey ?: createKey()
        val cipher = Cipher.getInstance(TRANSFORM)
        cipher.init(Cipher.ENCRYPT_MODE, key)
        cipher.updateAAD(c.packageName.toByteArray())
        val data = cipher.doFinal(value.toByteArray())
        val iv = cipher.iv
        check(iv.size == IV_SIZE)
        val out = file(c)
        val stream = out.startWrite()
        try {
            stream.write(iv)
            stream.write(data)
            out.finishWrite(stream)
        } catch (e: Exception) {
            out.failWrite(stream)
            throw e
        }
    }

    fun load(c: Context): String {
        val input = file(c)
        if (!input.baseFile.exists()) return ""
        val data = input.readFully()
        require(data.size > IV_SIZE + TAG_BITS / 8)
        val key = store().getKey(ALIAS, null) as? SecretKey ?: error("Key missing")
        val cipher = Cipher.getInstance(TRANSFORM)
        cipher.init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(TAG_BITS, data, 0, IV_SIZE))
        cipher.updateAAD(c.packageName.toByteArray())
        return String(cipher.doFinal(data, IV_SIZE, data.size - IV_SIZE), Charsets.UTF_8)
    }

    fun clear(c: Context) {
        val input = file(c)
        input.delete()
        val keyStore = store()
        if (keyStore.containsAlias(ALIAS)) keyStore.deleteEntry(ALIAS)
        check(!input.baseFile.exists())
    }
}
