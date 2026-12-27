# 千寻客服 · Qianxun Desk

千寻客服的原生坐席客户端，使用 Go 和 MyGo 构建。登录需要已授权的客服账号。服务端、网页后台、用户数据和签名材料由部署方独立管理。

## 下载与测试

日常使用请从 [千寻客服](https://chat.qianxunjuhe.com/) 获取已验证的版本。[预览构建](https://github.com/smkicat/qianxun-desk/releases) 供开发测试，使用同一客服服务，请使用测试账号。

| 平台 | 预览产物 | 限制 |
| --- | --- | --- |
| Windows x64 | 安装程序、便携程序 | 无 Authenticode 签名 |
| Android ARM64 | APK | 独立预览包名，测试签名，不能覆盖正式包 |
| macOS | 通用 DMG | 本地签名，未经 Apple 公证 |
| iOS | ARM64 IPA | 未签名，不能直接安装。当前仅支持前台接待和提醒 |

请保留系统安全检查。勿在公开 issue 中上传会话、凭据、真实客户信息或未脱敏的日志。

## 开发

使用 go.mod 指定的 Go 工具链。在 Windows 上使用 `go test ./...` 和 `go vet ./...`，在对应系统上执行 `python scripts/build.py windows`、`android`、`macos` 或 `ios`。请使用干净的临时检出目录，脚本会调整该目录的打包配置。Android 需要 JDK 21、SDK 36 和 NDK，苹果平台需要装有 Xcode 的 Mac。

## 编译与发布

版本号由 VERSION、mygo.json 和 main.go 共同校验。维护者可以在 Actions 中手动运行 Client packages，或推送 `build/vX.Y.Z` 标签验证全部平台。推送 `preview/vX.Y.Z` 会在四个平台构建成功、待发布提交属于 main 分支后发布 GitHub 预览版及 SHA-256 校验清单。预览流程不使用正式签名密钥。

项目沿用 Apache-2.0 许可，详见 [LICENSE](LICENSE) 和 [第三方声明](THIRD_PARTY_NOTICES.md)。
