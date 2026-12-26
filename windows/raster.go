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

// hundred vẽ số 100 lên icon. Ba chữ số viết bằng font thì tràn ra mép ở cỡ 16, 20.
func (c *canvas) hundred() {
	const white = 0xFFFFFF
	k := float64(c.w) / 16
	px := func(v float64) float64 { return math.Round(v * k) } // tròn điểm ảnh thì mới nét
	flag, stem, gap, wide := px(1), px(2), math.Floor(k+0.25), px(4)
	top, high := px(4), px(12)-px(4)
	x := math.Floor((float64(c.w)-flag-stem-2*gap-2*wide)/2) + flag
	c.roundRect(x, top, stem, high, 0, white)
	ax, ay, bx, by := x+0.5*k, top+0.65*k, -flag-0.1*k, 1.2*k // nét xiên của số 1
	c.shape(0, top-k, x+stem, top+high, white, func(px, py float64) float64 {
		t := math.Max(0, math.Min(1, ((px-ax)*bx+(py-ay)*by)/(bx*bx+by*by)))
		return math.Hypot(px-ax-bx*t, py-ay-by*t) - 0.65*k
	})
	x += stem
	for i := 0; i < 2; i++ {
		x += gap
		cx, cy, r := x+wide/2, top+high/2, wide/2
		c.shape(x-1, top-1, x+wide+1, top+high+1, white, func(px, py float64) float64 {
			d := math.Hypot(px-cx, math.Max(math.Abs(py-cy)-high/2+r, 0)) - r
			return math.Max(d, -d-1.2*k) // chỉ giữ phần viền
		})
		x += wide
	}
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

// icon vẽ cái ghim hoặc dấu X trong ô vuông. Ghim nghiêng là chưa ghim, ghim đứng tô kín là đang ghim.
func (c *canvas) icon(kind string, x, y, size float64, col uint32) {
	lines := [][4]float64{{4, 4, 12, 12}, {12, 4, 4, 12}}
	if kind != "x" {
		lines = [][4]float64{{5.2, 1.8, 10.8, 1.8}, {6.1, 1.8, 6.1, 5.8}, {6.1, 5.8, 4, 8.3}, {4, 8.3, 4, 9.6}, {4, 9.6, 12, 9.6},
			{12, 9.6, 12, 8.3}, {12, 8.3, 9.9, 5.8}, {9.9, 5.8, 9.9, 1.8}, {8, 9.6, 8, 14.4}}
	}
	k, sin, cos := size/16, 0.0, 1.0
	if kind == "pin" {
		sin, cos = math.Sincos(42 * math.Pi / 180)
	}
	c.shape(x, y, x+size, y+size, col, func(px, py float64) float64 {
		u, v := (px-x)/k-8, (py-y)/k-8
		u, v = u*cos+v*sin+8, v*cos-u*sin+8
		d := math.Inf(1)
		for _, l := range lines {
			bx, by := l[2]-l[0], l[3]-l[1]
			t := math.Max(0, math.Min(1, ((u-l[0])*bx+(v-l[1])*by)/(bx*bx+by*by)))
			d = math.Min(d, math.Hypot(u-l[0]-bx*t, v-l[1]-by*t)-0.65)
		}
		if half := 1.9 + math.Max(0, math.Min(1, (v-5.8)/2.5))*2.1; kind == "pinned" && v > 1.8 && v < 9.6 && math.Abs(u-8) < half {
			d = math.Min(d, -1)
		}
		return d * k
	})
}
