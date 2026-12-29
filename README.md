# gocaptcha
一个简单的Go语言实现的验证码

### 图片实例

![image](https://raw.githubusercontent.com/lifei6671/gocaptcha/master/example/image_1.jpg)
![image](https://raw.githubusercontent.com/lifei6671/gocaptcha/master/example/image_2.jpg)
![image](https://raw.githubusercontent.com/lifei6671/gocaptcha/master/example/image_3.jpg)
![image](https://raw.githubusercontent.com/lifei6671/gocaptcha/master/example/image_4.jpg)

## 简介

基于 Go 实现的图片验证码生成库，支持随机字符、线条和噪点。可以设置多种字体并按权重为每个字符随机选择字体。

## 实例

#### 安装

需要 Go 1.26 或更高版本。字体解析和绘制使用 [golang.org/x/image/font/opentype](https://pkg.go.dev/golang.org/x/image/font/opentype)，安装时自动引入。

```sh
go get github.com/lifei6671/gocaptcha/v2@v2.0.0
```

```go
import "github.com/lifei6671/gocaptcha/v2"
```

#### 字体 API 升级说明

从 v1 升级时，请将所有引用本库的导入路径改为 `github.com/lifei6671/gocaptcha/v2`，再执行 `go mod tidy` 和 `go test ./...`。详见 [v2.0.0 升级指南和性能对比](CHANGELOG.zh-CN.md#200---2026-12-29)。

`SetFonts`、`SetFontPath` 和绘制接口的用法保持不变。相同的字体、字号和坐标可能产生略有差异的像素。

`SetFontPath` 仍只扫描 `.ttf` 文件。可用 `SetFonts` 显式加载单个 TTF、OTF 文件或 TTC 集合，集合取第一款字体。

`FontFamily.Random` 和 `RandomWithFallback` 现在返回 `*opentype.Font`，`CachedFonts` 和 `WeightedCachedFonts` 返回 `[]*opentype.Font`，第二个返回值仍为 `error`。显式声明旧字体类型或调用旧字体方法的代码需要适配。

#### 代码
具体实例可以查看example目录，有生成的验证码图片。

```
	
func Get(w http.ResponseWriter, r *http.Request) {
	captchaImage := gocaptcha.New(dx, dy, gocaptcha.RandLightColor())
	err := captchaImage.
		DrawBorder(gocaptcha.RandDeepColor()).
		DrawNoise(gocaptcha.NoiseDensityHigh, gocaptcha.NewTextNoiseDrawer(gocaptcha.DefaultDPI)).
		DrawNoise(gocaptcha.NoiseDensityLower, gocaptcha.NewPointNoiseDrawer()).
		DrawLine(gocaptcha.NewBezier3DLine(), gocaptcha.RandDeepColor()).
		DrawText(gocaptcha.NewTwistTextDrawer(gocaptcha.DefaultDPI, gocaptcha.DefaultAmplitude, gocaptcha.DefaultFrequency), gocaptcha.RandText(4)).
		DrawLine(gocaptcha.NewBeeline(), gocaptcha.RandDeepColor()).
		//DrawLine(gocaptcha.NewHollowLine(), gocaptcha.RandLightColor()).
		DrawBlur(gocaptcha.NewGaussianBlur(), gocaptcha.DefaultBlurKernelSize, gocaptcha.DefaultBlurSigma).
		Error
	
	if err != nil {
		fmt.Println(err)
	}
	
	_ = captchaImage.Encode(w, gocaptcha.ImageFormatJpeg)
}

// 初始化字体
func init() {
	err := gocaptcha.SetFontPath("../fonts/")
	if err != nil {
		panic(err)
	}
}

```




