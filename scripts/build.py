"""Build one platform in an isolated Actions checkout."""
import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

platform = sys.argv[1]
signed = os.environ.get("CHANNEL") == "release"
config = Path("mygo.json")
app = json.loads(config.read_text(encoding="utf-8"))
version = app["version"]
if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version) or Path("VERSION").read_text().strip() != "v" + version:
    sys.exit("Inconsistent version")
if f'const version = "{version}"' not in Path("main.go").read_text(encoding="utf-8"):
    sys.exit("Unexpected application version")
out = Path("dist")
out.mkdir(exist_ok=False)
name = f"QianxunDesk-{version}"
target = {"windows":"windows/amd64", "android":"android/arm64", "macos":"darwin/universal", "ios":"ios"}[platform]

def run(*args):
    subprocess.run(args, check=True)

def collect(pattern, suffix):
    files = list(Path("build").glob(pattern))
    if len(files) != 1 or not files[0].is_file() or files[0].stat().st_size < 1024:
        sys.exit("Missing or ambiguous output: " + pattern)
    shutil.copyfile(files[0], out / (name + suffix))
    return files[0]

if platform in ("android","ios"):
    app.pop("updates", None)
if platform == "android":
    app.update(name="千寻客服", slug="qianxundesk")
    if signed:
        app["android"].update(keystore=os.environ["ANDROID_STORE"], keyAlias="qianxun-desk", v1Signing=True)
    else:
        app["identifier"] += ".preview"
        app["name"] += " 预览"
elif platform == "ios":
    app["ios"] = dict(distribution="unsigned")
    if signed:
        app["ios"] = dict(distribution="app-store", provisioningProfile=os.environ["IOS_PROFILE"],
                          buildNumber=os.environ["GITHUB_RUN_ID"] + "." + os.environ["GITHUB_RUN_ATTEMPT"])
elif platform == "macos" and signed:
    app["macos"] = dict(signingIdentity=os.environ["MAC_IDENTITY"], notarize=dict(keychainProfile="desk-notary"))

config.write_text(json.dumps(app, ensure_ascii=False), encoding="utf-8")
run("go","tool","mygo","build","-platform",target)
if platform == "windows":
    collect("windows-amd64/*-setup-*-amd64.exe","-windows-amd64-setup.exe")
    collect("windows-amd64/QianxunDesk.exe","-windows-amd64.exe")
    if signed:
        os.environ["QX_VERIFY_PACKAGE"] = "1"
        run("go","test","-count=1","-run","^TestWindowsRelease$",".")
        for file in ("update-windows-amd64.json",f"qianxundesk-{version}-windows-amd64.tar.gz"):
            shutil.copyfile(Path("build/windows-amd64") / file,out / file)
elif platform == "android":
    apk = collect("android/*.apk","-android-arm64.apk" if signed else "-android-arm64-preview.apk")
    tools = Path(os.environ["ANDROID_HOME"]) / "build-tools/36.0.0"
    run(tools/"zipalign","-c","-P","16","4",apk)
    meta = subprocess.check_output([tools/"aapt","dump","badging",apk],text=True)
    if f"package: name='{app['identifier']}'" not in meta or "native-code: 'arm64-v8a'" not in meta:
        sys.exit("Invalid Android package")
    cert = subprocess.check_output([tools/"apksigner","verify","--print-certs",apk],text=True)
    if signed and "certificate SHA-256 digest: 29ea73702ffc564f0357226b4ba1657c1ffdc201a89535411bef4229766a86a8" not in cert:
        sys.exit("Unexpected Android signer")
elif platform == "macos":
    dmg = collect("darwin-*/*.dmg","-macos-universal.dmg")
    run("hdiutil","verify",dmg)
    if signed:
        run("xcrun","stapler","validate",dmg)
else:
    ipa = collect("ios-arm64/*.ipa","-ios.ipa" if signed else "-ios-unsigned.ipa")
    run("unzip","-tq",ipa)
