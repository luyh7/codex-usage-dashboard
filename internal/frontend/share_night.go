package frontend

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The sky stays dark behind the figures on the left. Most of the scene is
// aligned to a four-point pixel grid on the 600 × 400 postcard.
func shareNightArt(p *ui.Painter) {
	p.FillGradient(ui.Rect{W: 600, H: 400}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{At: 0, Color: s.Hex("#0b1737")},
		{At: .38, Color: s.Hex("#303b81")},
		{At: .52, Color: s.Hex("#8e89dc")},
		{At: .66, Color: s.Hex("#83f8dc")},
	}}, 0)
	p.FillRadialGradient(ui.Rect{W: 600, H: 320}, ui.RadialGradient{
		Center: ui.Point{X: .08, Y: .42}, Radius: 380,
		Stops: []ui.GradientStop{{At: 0, Color: s.Hex("#091e3c")}, {At: .7, Color: s.Hex("#10224ac9")}, {At: 1, Color: s.Hex("#10224a00")}},
	}, 0)
	block := func(x, y, w, h int, color s.Color) {
		p.Fill(ui.Rect{X: float32(x), Y: float32(y), W: float32(w), H: float32(h)}, color, 0)
	}
	glow := func(x, y, r int, c s.Color) {
		p.FillRadialGradient(ui.Rect{X: float32(x - r), Y: float32(y - r), W: float32(2 * r), H: float32(2 * r)}, ui.RadialGradient{
			Radius: float32(r), Stops: []ui.GradientStop{{At: 0, Color: c}, {At: 1, Color: c.Alpha(0)}},
		}, 0)
	}
	ice, gold := s.Hex("#94ffdc"), s.Hex("#ffeca9")
	for i := range 125 {
		x, y := (i*157+23)%600, (i*i*11+i*23+13)%202
		if x > 324 || y < 18 {
			block(x, y, 2, 2, ice.Alpha(.34+.14*float32(i%5)))
		}
	}
	for _, star := range [][2]int{{328, 48}, {372, 142}, {504, 36}, {560, 116}, {460, 108}, {332, 176}} {
		x, y := star[0], star[1]
		glow(x, y, 14, ice.Alpha(.42))
		block(x-1, y-6, 2, 12, ice)
		block(x-5, y-1, 10, 2, paper)
	}
	for i := range 14 {
		block(500+4*i, 88-2*i, 5, 2, ice.Alpha(1-float32(i)/14))
	}
	glow(416, 76, 74, gold.Alpha(.29))
	// Crescent with a warm lower rim.
	for y := -7; y <= 7; y++ {
		for x := -7; x <= 7; x++ {
			r := x*x + y*y
			if r <= 55 && (x-3)*(x-3)+(y+3)*(y+3) > 43 {
				color := gold
				if r < 43 || y < 0 {
					color = s.Hex("#fffcd9")
				}
				block(416+x*4, 76+y*4, 4, 4, color)
			}
		}
	}

	// Elevations every forty points, with the moonlit slopes facing left.
	ridge := func(rock, rim s.Color, heights [16]int) {
		for i := range 150 {
			a, b := heights[i/10], heights[i/10+1]
			y := ((a*(10-i%10)+b*(i%10))/40 + (i*13+i*i)%3 - 1) * 4
			block(i*4, y, 4, 400-y, rock)
			if a > b && i%7 != 2 {
				block(i*4, y, 4, 4+(i*7%4)*4, rim)
			}
		}
	}
	ridge(s.Hex("#515699"), s.Hex("#989de8"), [16]int{232, 252, 268, 248, 256, 240, 264, 232, 212, 176, 216, 232, 212, 188, 204, 148})
	ridge(s.Hex("#283365"), s.Hex("#4f6ca0"), [16]int{256, 280, 264, 288, 280, 276, 248, 268, 244, 224, 264, 244, 232, 228, 224, 196})
	cliff := s.Hex("#0c1c3d")
	ridge(cliff, s.Hex("#205371"), [16]int{268, 280, 296, 288, 304, 300, 284, 304, 288, 304, 280, 276, 276, 276, 264, 260})
	for _, x := range []int{412, 428, 544, 552, 572, 592} {
		y := 268 - (x-436)/8
		block(x, y, 4, 16, s.Hex("#2b947f"))
		block(x-4, y+4, 4, 4, ice)
		block(x, y-4, 4, 4, gold)
	}
	block(440, 272, 104, 8, cliff)

	// A little stargazer, with a scarf trailing in the wind.
	palette := map[byte]s.Color{
		'#': cliff, '+': ice, 'W': paper, 'b': s.Hex("#aeddee"), 'v': s.Hex("#7586ca"),
		'o': s.Hex("#ffab72"), 'r': s.Hex("#ef6477"), 's': s.Hex("#23507a"),
	}
	glow(486, 174, 22, ice.Alpha(.55))
	for row, line := range []string{
		"          ++",
		"         +WW+",
		"          ++",
		"          #",
		"          #",
		"    ##############",
		"  ##WWWWWWWWWWWWbb##",
		" #WWWWWWWWWWWWWWbbbv#",
		"#WW############WWbbv#",
		"#W##############Wbbv##",
		"#W##++#####++###Wbv#bb#",
		"#W##++#####++###Wbv#++#",
		"#W##++#####++###Wbv#vv#",
		"#W#####s##s#####Wbv###",
		"#bW#####ss#####Wbbvv#",
		" #bWWWWWWWWWWWWbbvv#        oooo",
		"  ##bbbbbbbbbbbbv##       oorrrrooo",
		"    #oooooooooorrr##   ooorrr    rr",
		"    #rrrrrrrrrrrrrooooorrr",
		"   #bb#WWWWWWbb#bb#rrrr",
		"   #b#WW++++Wbb#Wbv#",
		"   #v#WWWWWWbbb#bbv#",
		"    ##bbbbbbbvv#vv#",
		"     ###########",
		"    #WWbb# #WWbb#",
		"    ###### ######",
	} {
		for i := 0; i < len(line); {
			j := i + 1
			for j < len(line) && line[j] == line[i] {
				j++
			}
			if line[i] != ' ' {
				block(444+i*4, 168+row*4, (j-i)*4, 4, palette[line[i]])
			}
			i = j
		}
	}
}
