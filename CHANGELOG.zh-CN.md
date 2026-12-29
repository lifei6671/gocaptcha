# 更新日志

## 2.0.0 - 2026-12-29

gocaptcha v2 将字体引擎迁移到 [OpenType](https://pkg.go.dev/golang.org/x/image/font/opentype)，移除了对 `github.com/golang/freetype` 的依赖。与 v1.0.3 相比，生成一张 220 × 80 PNG 验证码的实测耗时下降 **13.0%**，内存分配次数从 **275 次降到 225 次**。大字号并发文字噪声的分配量降幅最大，达到 **97.4%**。

**升级前请确认两项变化**。最低 Go 版本从 1.21 提升至 **1.26.0**，模块路径增加 **`/v2`**。如果只使用常规验证码绘制接口，通常只需升级工具链和调整导入路径。直接操作字体对象的项目还需检查下方四个方法。

### 从 v1 升级

1. 将开发环境、CI 和容器构建阶段的 Go 工具链升级至 1.26 或更高版本。
2. 在应用模块目录安装 v2。

```sh
go get github.com/lifei6671/gocaptcha/v2@v2.0.0
```

3. 更新业务代码、测试和示例中的导入路径。包名仍为 `gocaptcha`。

```diff
- import "github.com/lifei6671/gocaptcha"
+ import "github.com/lifei6671/gocaptcha/v2"
```

4. 检查下面的类型变化，完成适配后整理依赖并运行测试。

```sh
go mod tidy
go test ./...
```

按 [Go 主版本规则](https://go.dev/doc/modules/major-version)，v1 和 v2 是两个独立模块。旧导入路径不会自动切换到 v2。两者同时存在时，`FontFamily` 等类型不能直接混用，向 v1 注册的字体也不会出现在 v2 的 `DefaultFontFamily` 中。若暂时无法升级工具链，可继续使用原路径和 `v1.0.3` 标签。

### API 兼容性

`New`、`SetFonts`、`SetFontPath`、`NewTextDrawer`、`NewTwistTextDrawer`、`NewTextNoiseDrawer`、`DrawNoise`、`DrawText` 和 `Encode` 的调用方式保持不变。以下四个 `*FontFamily` 方法的第一个返回值发生变化，第二个返回值仍为 `error`。

| 方法 | v1.0.3 | v2.0.0 |
| --- | --- | --- |
| `Random()` | `*truetype.Font` | `*opentype.Font` |
| `RandomWithFallback()` | `*truetype.Font` | `*opentype.Font` |
| `CachedFonts()` | `[]*truetype.Font` | `[]*opentype.Font` |
| `WeightedCachedFonts()` | `[]*truetype.Font` | `[]*opentype.Font` |

显式声明字体类型的字段、接口、函数签名和测试替身需要改用 `golang.org/x/image/font/opentype`。使用 `:=` 接收结果时仍需检查后续调用的旧字体方法。例如，原先通过 `f.Index(r)` 判断字符是否有对应字形，现在需要处理查询错误。

```go
func hasGlyph(f *opentype.Font, r rune) (bool, error) {
    id, err := f.GlyphIndex(nil, r)
    if err != nil {
        return false, err
    }
    return id != 0, nil
}
```

`golang.org/x/image` 从 `v0.22.0` 升至 `v0.49.0`。如果应用的其他部分仍使用 FreeType，请保留它们所需的依赖，交由 `go mod tidy` 清理未使用的模块。

### 性能对比

下表按 **v1.0.3 → v2.0.0** 展示每次操作的中位数。前四项画布均为 220 × 80。

| 场景 | 耗时 | 耗时降幅 | 分配字节数 B/op | 分配次数 allocs/op | 次数降幅 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 普通文字 | 289.2 → 193.3 µs | 33.2% | 249,712 → 8,812 | 79 → 10 | 87.3% |
| 扭曲文字 | 427.0 → 333.9 µs | 21.8% | 498,202 → 249,637 | 89 → 18 | 79.8% |
| 高密度文字噪声 | 501.9 → 379.5 µs | 24.4% | 342,888 → 220,210 | 149 → 128 | 14.1% |
| **完整 PNG 生成** | **1.995 → 1.735 ms** | **13.0%** | **1,755,714 → 1,496,655** | **275 → 225** | **18.2%** |
| 密集双字符噪声，180 × 60 | 23.115 → 19.702 ms | 14.8% | 3,586,423 → 2,005,798 | 4,853 → 922 | 81.0% |
| 并发文字噪声，540 × 180，300 DPI | 27.351 → 11.961 ms | 56.3% | 94,353,877 → 2,464,108 | 3,031 → 32 | 98.9% |

完整 PNG 测试涵盖创建画布、绘制高密度文字噪声、绘制扭曲文本 `A7b9` 和 PNG 编码，输出写入 `io.Discard`，不包含网络或磁盘耗时。其余各项单独测量绘制过程。并发项按总耗时除以完成的操作数计算，不能直接推算单个请求的延迟。B/op 反映累计分配量，进程常驻内存和峰值需要单独测量。

**测试条件**为 Windows amd64、Intel Core i9-13900KF、Go 1.26.10、`GOMAXPROCS=4`。两个版本使用相同的[基准代码](https://github.com/lifei6671/gocaptcha/blob/v2.0.0/benchmark_test.go)和仓库字体，字体预加载在计时前完成。交替运行 7 轮，前四项每轮 400 次，后两项每轮 20 次。实际收益会随字体、画布、噪声密度和并发量变化。

### 内存与并发

- 普通字号按字体、字号和 DPI 复用绘制对象。绘制期间独占对象，每个 `FontFamily` 最多保留 128 个空闲对象，降低重复创建成本。该上限只约束空闲对象数量，缓存仍会占用部分常驻内存。
- 折算后超过 96 像素的字号在单次绘制中复用字形缓冲区，避免将大块临时内存长期留在字体缓存中。
- 简化加权字体选择，减少重复构造临时映射、字符切片和颜色对象。并发生成时建议各任务使用独立的画布和绘制器，共享同一个字体家族。

### 渲染效果与上线检查

- `SetFontPath` 仍递归扫描小写 `.ttf` 文件。OTF 和 TTC 请用 `SetFonts` 显式指定文件路径，TTC 集合取第一款字体。
- 字体引擎变化可能影响字形边缘、抗锯齿和字符位置。多字符噪声按实际字号和 DPI 计算字距，并修正了非零原点画布上的文字定位。相同输入的输出像素可能与 v1 有差异。
- 建议用生产字体、常用字符集和实际 DPI 生成样图，检查缺字、裁切、字符间距和噪声遮挡。使用像素快照的项目请先确认视觉差异，再更新基准图。
- 发布前已通过 `go test ./...`、`go test -race ./...`、`go vet ./...` 和 `go mod verify`。回归覆盖字体加载与回退、字距缩放、非零原点、并发绘制和缓存复用的像素一致性。

[查看 v1.0.3 到 v2.0.0 的完整变更](https://github.com/lifei6671/gocaptcha/compare/v1.0.3...v2.0.0)
