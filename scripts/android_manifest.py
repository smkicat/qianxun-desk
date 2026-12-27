"""Create the Android update envelope checked by the native client."""
import base64
import hashlib
import json
import os
import subprocess
import tempfile


def write_manifest(apk, version, version_code, signer):
    payload = json.dumps(dict(
        package="com.qianxunjuhe.desk", platform="android", abi="arm64-v8a",
        version=version, versionCode=version_code, file=apk.name,
        size=apk.stat().st_size, sha256=hashlib.sha256(apk.read_bytes()).hexdigest(),
        signer=signer,
    ), separators=(",", ":")).encode()
    key = subprocess.check_output([
        "openssl", "pkcs12", "-in", os.environ["ANDROID_STORE"], "-nocerts",
        "-noenc", "-passin", "env:MYGO_ANDROID_KEYSTORE_PASSWORD",
    ])
    # Keep the extracted key in memory. Never log it or write it to the checkout.
    with tempfile.NamedTemporaryFile() as data:
        data.write(payload)
        data.flush()
        signature = subprocess.check_output(
            ["openssl", "dgst", "-sha256", "-sign", "/dev/stdin", data.name], input=key
        )
    envelope = {k: base64.b64encode(v).decode() for k, v in
                (("payload", payload), ("signature", signature))}
    manifest = apk.with_name("android.json")
    manifest.write_text(json.dumps(envelope), encoding="utf-8")
    subprocess.run(["go","test","-count=1","-run","^TestSignedAPKBundle$","./internal/dutyandroid"],
                   env={**os.environ, "QX_ANDROID_BUNDLE": str(manifest.parent.resolve())}, check=True)
