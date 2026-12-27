# 千寻客服 · Qianxun Desk

千寻客服的原生坐席客户端，使用 Go 和 MyGo 构建。登录需要已授权的客服账号。服务端、网页后台、用户数据和签名材料由部署方独立管理。

## 下载与测试

日常使用请从 [千寻客服](https://chat.qianxunjuhe.com/) 获取已验证的版本。[预览构建](https://github.com/smkicat/qianxun-desk/releases) 供开发测试，使用同一客服服务，请使用测试账号。

| 平台 | 预览产物 | 限制 |
| --- | --- | --- |
| Windows x64 | 安装程序、便携程序 | 无 Authenticode 签名 |
| Android ARM64 | APK | 独立预览包名，测试签名，不能覆盖正式包 |
| macOS | 通用 DMG | 本地签名，未经 Apple 公证 |

请保留系统安全检查。勿在公开 issue 中上传会话、凭据、真实客户信息或未脱敏的日志。

## 开发

使用 go.mod 指定的 Go 工具链。在 Windows 上使用 `go test ./...` 和 `go vet ./...`，在对应系统上执行 `python scripts/build.py windows`、`android` 或 `macos`。请使用干净的临时检出目录，脚本临时调整打包配置，结束后还原原文件。Android 需要 JDK 21、SDK 36 和 NDK，苹果平台需要装有 Xcode 的 Mac。

## 编译与发布

版本号由 VERSION、mygo.json 和 main.go 共同校验。维护者在 Actions 中手动运行 Client packages 时默认只编译 macOS 通用 DMG。取消勾选 mac_only 可编译全部平台，也可以推送 `build/vX.Y.Z` 标签验证全部平台。推送 `preview/vX.Y.Z` 会在三个平台构建成功、待发布提交属于 main 分支后发布 GitHub 预览版及 SHA-256 校验清单。构建和预览标签可以追加 -r1、-r2 等后缀重试，避免移动已发布的标签。预览流程不使用正式签名密钥。

### 正式版

仅允许维护者为已验收的 main 提交创建 `publish/vX.Y.Z`。请先限制发布标签的创建和变更权限，为下列 GitHub Environments 配置发布标签限制和审核。凭据只放在对应环境中，不要放进仓库或普通构建任务。

| 环境 | 签名材料 |
| --- | --- |
| release-windows | MYGO_UPDATER_PRIVATE_KEY，用于 MyGo 应用内更新，不能替代 Authenticode |
| release-android | APK_P12_BASE64、MYGO_ANDROID_KEYSTORE_PASSWORD，沿用正式包签名，APK 和更新清单都需通过校验 |
| release-macos | 环境变量 MAC_IDENTITY，机密 MAC_P12_BASE64、MAC_P12_PASSWORD、NOTARY_KEY_BASE64、NOTARY_KEY_ID、NOTARY_ISSUER，用于 Developer ID 签名和公证 |

正式版本缺少任一签名材料或未通过验收时停止发布。GitHub Releases 与线上客服更新源分开管理。发布不会修改线上下载页或触发生产自动升级。

项目沿用 Apache-2.0 许可，详见 [LICENSE](LICENSE) 和 [第三方声明](THIRD_PARTY_NOTICES.md)。
