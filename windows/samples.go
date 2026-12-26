package main

import "time"

type sample struct {
	name string
	v    view
	bar  int // chỉ dùng cho ô ghim
}

// samples: số liệu mẫu để xem thử giao diện, không phải số thật.
func samples() []sample {
	now := time.Date(2026, 12, 25, 15, 20, 0, 0, time.Local)
	at := func(d, h, m int) *float64 {
		v := float64(time.Date(2026, 12, d, h, m, 0, 0, time.Local).Unix())
		return &v
	}
	n := float64(now.Unix())
	five, week := &window{64, at(25, 16, 50), n - 20}, &window{71, at(30, 8, 0), n - 20}
	tok := tokens{Has: true, Spans: map[string]*span{
		"today": {N: 1300000, C: 57100000, Projects: []row{{Name: "web-shop", N: 1300000}}, Models: []row{{Name: "Opus 5.6", N: 1300000}}},
		"week":  {},
		"month": {N: 26400000, C: 1400000000, Projects: []row{{Name: "web-shop", N: 8500000}, {Name: "mobile-app", N: 6700000}, {Name: "customer-support-dashboard", N: 3700000},
			{Name: "api-gateway", N: 3000000}, {Name: "landing", N: 2100000}, {Name: "docs", N: 1500000}, {Name: "scripts", N: 600000}, {Name: "blog", N: 200000}, {ID: "…", N: 100000, More: 3}},
			Models: []row{{Name: "Opus 5.6", N: 25000000}, {Name: "Haiku 5.5", N: 1400000}}}}}
	for i, k := range []int64{970, 1050, 910, 510, 400, 1030, 1080, 940, 1110, 1000, 560, 420, 1020, 1600} {
		tok.Days = append(tok.Days, day{now.AddDate(0, 0, i-13), k * 1000, k * 43000})
	}
	base := view{Lang: "vi", Dark: true, Now: n, Loaded: true, Five: five, Week: week, Span: "month"}
	with := func(name string, f func(v *view)) sample { v := base; f(&v); return sample{name: name, v: v} }
	return []sample{
		with("day-du-toi", func(v *view) { v.Tok = tok }),
		with("day-du-toi-en", func(v *view) { v.Tok, v.Lang = tok, "en" }),
		with("day-du-sang-en", func(v *view) { v.Tok, v.Dark, v.Lang, v.Span, v.Hot = tok, false, "en", "today", "d9" }),
		with("khong-xai-claude-code", func(v *view) { v.Five = &window{82, at(25, 16, 50), n - 20}; v.Hot = "refresh" }),
		with("cho-so-moi", func(v *view) {
			v.Waiting = true
			v.Week = &window{99, at(30, 8, 0), n - 260}
			v.Five = &window{6, at(25, 19, 20), n - 260}
		}),
		with("ultra", func(v *view) { v.Five, v.Dark = nil, false }),
		with("chua-co-claude-code", func(v *view) { v.Five, v.Week, v.Note = nil, nil, "no_cli" }),
		with("chua-dang-nhap-en", func(v *view) { v.Five, v.Week, v.Note, v.Lang, v.Dark = nil, nil, "login", "en", false }),
		with("goi-free", func(v *view) { v.Five, v.Week, v.Note = nil, nil, "no_data" }),
		with("dang-dang-nhap", func(v *view) { v.Five, v.Week, v.Busy = nil, nil, "login" }),
		with("man-hinh-thap", func(v *view) { v.Tok, v.MaxH, v.Asking = tok, 545, true }),
		with("dang-tai", func(v *view) { v.Five, v.Week, v.Loaded = nil, nil, false }),
		with("dang-ghim-en", func(v *view) { v.Pinned, v.Lang, v.Dark = true, "en", false }),
	}
}

// pinSamples: ô ghim ở các tình huống khác nhau.
func pinSamples() []sample {
	base := samples()[0].v
	reset := *base.Five.ResetsAt
	with := func(name string, bar int, f func(v *view)) sample { v := base; f(&v); return sample{name, v, bar} }
	return []sample{
		with("ghim-toi", barNone, func(v *view) {}),
		with("ghim-toi-re-chuot", barTop, func(v *view) { v.Five, v.Hot = &window{82, &reset, v.Now}, "unpin" }),
		with("ghim-sang-en", barBottom, func(v *view) {
			v.Five, v.Dark, v.Lang, v.Hot = &window{100, &reset, v.Now}, false, "en", "close"
		}),
		with("ghim-so-cu", barNone, func(v *view) { v.Five = &window{64, &reset, v.Now - 2700} }),
		with("ghim-ultra", barNone, func(v *view) { v.Five = nil }),
		with("ghim-chua-co-so", barTop, func(v *view) { v.Five, v.Week, v.Note = nil, nil, "no_cli" }),
		with("ghim-dang-tai", barNone, func(v *view) { v.Five, v.Week, v.Loaded = nil, nil, false }),
	}
}
