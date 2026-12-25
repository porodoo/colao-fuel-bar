// Vẽ hình khối bằng tay (bo góc mịn), để không phải kèm thư viện nào.
package main

import "math"

type canvas struct {
	w, h int
	px   []uint32 // 0xAARRGGBB
}

func newCanvas(w, h int) *canvas { return &canvas{w, h, make([]uint32, w*h)} }

func (c *canvas) blend(x, y int, col uint32, a float64) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h || a <= 0 {
		return
	}
	d := c.px[y*c.w+x]
	da := float64(d>>24) / 255
	out := a + da*(1-a)
	mix := func(shift uint) uint32 {
		s, t := float64(col>>shift&255), float64(d>>shift&255)
		return uint32((s*a+t*da*(1-a))/out+0.5) << shift
	}
	c.px[y*c.w+x] = uint32(out*255+0.5)<<24 | mix(16) | mix(8) | mix(0)
}

// shape tô những điểm có khoảng cách tới hình < 0.
func (c *canvas) shape(x0, y0, x1, y1 float64, col uint32, dist func(x, y float64) float64) {
	for y := int(math.Floor(y0)); y < int(math.Ceil(y1)); y++ {
		for x := int(math.Floor(x0)); x < int(math.Ceil(x1)); x++ {
			c.blend(x, y, col, math.Min(1, 0.5-dist(float64(x)+0.5, float64(y)+0.5)))
		}
	}
}

func (c *canvas) roundRect(x, y, w, h, r float64, col uint32) {
	r = math.Min(r, math.Min(w, h)/2)
	c.shape(x-1, y-1, x+w+1, y+h+1, col, func(px, py float64) float64 {
		qx, qy := math.Abs(px-x-w/2)-w/2+r, math.Abs(py-y-h/2)-h/2+r
		return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
	})
}

// gauge: icon của app, đồng hồ xăng.
func gauge(size int) *canvas {
	c, k := newCanvas(size, size), float64(size)/40
	c.roundRect(0, 0, 40*k, 40*k, 9*k, 0x13212F)
	const cx, cy = 20.0, 25.5
	arc := func(from, to float64, col uint32) {
		a, b := from*math.Pi/180, to*math.Pi/180
		c.shape(0, 0, 40*k, 40*k, col, func(x, y float64) float64 {
			dx, dy := x/k-cx, y/k-cy
			ring := math.Abs(math.Hypot(dx, dy)-12) - 2.2
			return k * math.Max(ring, math.Max(math.Sin(a)*dx-math.Cos(a)*dy, -math.Sin(b)*dx+math.Cos(b)*dy))
		})
	}
	arc(180, 236, 0x4A8CF7)
	arc(243, 297, 0xF1A24C)
	arc(304, 360, 0xEE5A55)
	c.shape(0, 0, 40*k, 40*k, 0xFFFFFF, func(x, y float64) float64 {
		px, py, bx, by := x/k-cx, y/k-cy, 7.0, -8.0
		t := math.Max(0, math.Min(1, (px*bx+py*by)/(bx*bx+by*by)))
		return k * math.Min(math.Hypot(px-bx*t, py-by*t)-1.3, math.Hypot(px, py)-3.1)
	})
	return c
}
