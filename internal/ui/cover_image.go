package ui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
)

// resizeImageSmooth scales src to width x height. It blends neighbouring pixels
// when enlarging and averages the pixels a target covers when shrinking.
func resizeImageSmooth(src image.Image, width, height int) *image.RGBA {
	if src == nil || width <= 0 || height <= 0 || src.Bounds().Empty() {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	bounds := src.Bounds()
	pixels := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(pixels, pixels.Bounds(), src, bounds.Min, draw.Src)

	columns := resizeSpans(width, bounds.Dx())
	narrowed := make([]float32, width*bounds.Dy()*4)
	for y := 0; y < bounds.Dy(); y++ {
		row := pixels.Pix[y*pixels.Stride:]
		for x, span := range columns {
			out := narrowed[(y*width+x)*4:][:4]
			for i, weight := range span.weights {
				in := row[(span.first+i)*4:][:4]
				for c := range out {
					out[c] += float32(in[c]) * weight
				}
			}
		}
	}

	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	line := make([]float32, width*4)
	for y, span := range resizeSpans(height, bounds.Dy()) {
		clear(line)
		for i, weight := range span.weights {
			for x, value := range narrowed[(span.first+i)*width*4:][:width*4] {
				line[x] += value * weight
			}
		}
		out := dst.Pix[y*dst.Stride:]
		for x, value := range line {
			out[x] = uint8(min(value+0.5, 255))
		}
	}
	return dst
}

// resizeSpan holds the source pixels that make up one target pixel.
type resizeSpan struct {
	first   int
	weights []float32
}

func resizeSpans(targetSize, sourceSize int) []resizeSpan {
	scale := float64(sourceSize) / float64(targetSize)
	reach := max(scale, 1)
	spans := make([]resizeSpan, targetSize)
	for i := range spans {
		center := (float64(i)+0.5)*scale - 0.5
		first := max(0, int(math.Ceil(center-reach)))
		last := min(sourceSize-1, int(math.Floor(center+reach)))
		weights := make([]float32, last-first+1)
		total := float32(0)
		for j := range weights {
			weights[j] = float32(1 - math.Abs(float64(first+j)-center)/reach)
			total += weights[j]
		}
		for j := range weights {
			weights[j] /= total
		}
		spans[i] = resizeSpan{first: first, weights: weights}
	}
	return spans
}

// colorBits is how much of each channel is kept to group similar colors.
const colorBits = 6

func colorBin(r, g, b uint8) int {
	const drop = 8 - colorBits
	return int(r>>drop)<<(2*colorBits) | int(g>>drop)<<colorBits | int(b>>drop)
}

type colorCount struct {
	channels [3]uint8
	count    int
}

// imagePalette picks up to size colors that suit img, by median cut.
func imagePalette(img *image.RGBA, size int) color.Palette {
	type binTotal struct{ r, g, b, count int }
	bins := make([]binTotal, 1<<(3*colorBits))
	for i := 0; i+3 < len(img.Pix); i += 4 {
		r, g, b := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
		bin := &bins[colorBin(r, g, b)]
		bin.r += int(r)
		bin.g += int(g)
		bin.b += int(b)
		bin.count++
	}
	var colors []colorCount
	for _, bin := range bins {
		if bin.count > 0 {
			colors = append(colors, colorCount{
				channels: [3]uint8{uint8(bin.r / bin.count), uint8(bin.g / bin.count), uint8(bin.b / bin.count)},
				count:    bin.count,
			})
		}
	}

	boxes := []colorBox{newColorBox(colors)}
	for len(boxes) < size {
		widest := 0
		for i := range boxes {
			if boxes[i].priority > boxes[widest].priority {
				widest = i
			}
		}
		if boxes[widest].priority == 0 {
			break
		}
		low, high := boxes[widest].split()
		boxes[widest] = low
		boxes = append(boxes, high)
	}

	palette := make(color.Palette, len(boxes))
	for i, box := range boxes {
		palette[i] = box.average()
	}
	return palette
}

type colorBox struct {
	colors   []colorCount
	channel  int
	priority float64
}

func newColorBox(colors []colorCount) colorBox {
	box := colorBox{colors: colors}
	low, high := [3]uint8{255, 255, 255}, [3]uint8{}
	count := 0
	for _, c := range colors {
		count += c.count
		for i, value := range c.channels {
			low[i] = min(low[i], value)
			high[i] = max(high[i], value)
		}
	}
	spread := 0
	for i := range low {
		if s := int(high[i]) - int(low[i]); s > spread {
			spread, box.channel = s, i
		}
	}
	// The square root keeps small areas of a distinct color in the palette.
	box.priority = float64(spread) * math.Sqrt(float64(count))
	return box
}

// split cuts the box in two along its widest channel, with about half of the
// pixels on each side. The box holds at least two colors.
func (b colorBox) split() (colorBox, colorBox) {
	slices.SortFunc(b.colors, func(x, y colorCount) int {
		return int(x.channels[b.channel]) - int(y.channels[b.channel])
	})
	total := 0
	for _, c := range b.colors {
		total += c.count
	}
	cut, seen := 1, b.colors[0].count
	for cut < len(b.colors)-1 && seen < total/2 {
		seen += b.colors[cut].count
		cut++
	}
	return newColorBox(b.colors[:cut]), newColorBox(b.colors[cut:])
}

func (b colorBox) average() color.RGBA {
	total, count := [3]int{}, 0
	for _, c := range b.colors {
		count += c.count
		for i, value := range c.channels {
			total[i] += int(value) * c.count
		}
	}
	if count == 0 {
		return color.RGBA{A: 255}
	}
	return color.RGBA{R: uint8(total[0] / count), G: uint8(total[1] / count), B: uint8(total[2] / count), A: 255}
}

// ditherToPalette reduces img to size colors of its own and spreads the
// rounding error over neighbouring pixels (Floyd-Steinberg).
func ditherToPalette(img *image.RGBA, size int) *image.Paletted {
	palette := imagePalette(img, size)
	channels := make([][3]int, len(palette))
	for i, c := range palette {
		rgba := c.(color.RGBA)
		channels[i] = [3]int{int(rgba.R), int(rgba.G), int(rgba.B)}
	}
	// nearest remembers the palette index for each color bin, plus one.
	nearest := make([]uint16, 1<<(3*colorBits))

	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	dst := image.NewPaletted(image.Rect(0, 0, width, height), palette)
	// Errors are in sixteenths, with a spare cell at both ends of the row.
	current, next := make([][3]int, width+2), make([][3]int, width+2)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			in := img.Pix[y*img.Stride+x*4:][:3]
			var want [3]int
			for c := range want {
				want[c] = max(0, min(255, int(in[c])+current[x+1][c]/16))
			}
			bin := colorBin(uint8(want[0]), uint8(want[1]), uint8(want[2]))
			if nearest[bin] == 0 {
				nearest[bin] = uint16(nearestColor(channels, want)) + 1
			}
			index := nearest[bin] - 1
			dst.Pix[y*dst.Stride+x] = uint8(index)
			for c := range want {
				miss := want[c] - channels[index][c]
				current[x+2][c] += miss * 7
				next[x][c] += miss * 3
				next[x+1][c] += miss * 5
				next[x+2][c] += miss
			}
		}
		current, next = next, current
		clear(next)
	}
	return dst
}

func nearestColor(channels [][3]int, want [3]int) int {
	best, bestDistance := 0, math.MaxInt
	for i, c := range channels {
		r, g, b := c[0]-want[0], c[1]-want[1], c[2]-want[2]
		if distance := r*r + g*g + b*b; distance < bestDistance {
			best, bestDistance = i, distance
		}
	}
	return best
}
