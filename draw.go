package main

import (
	"bscdelaymonitor/client"
	"fmt"
	"sort"

	"gonum.org/v1/plot"
	"gonum.org/v1/plot/plotter"
	"gonum.org/v1/plot/plotutil"
	"gonum.org/v1/plot/vg"
)

func draw(stats []*client.Stat) {
	// 按高度排序
	sort.Slice(stats, func(i, j int) bool {
		if stats[i].Height == stats[j].Height {
			return stats[i].Name < stats[j].Name
		}
		return stats[i].Height < stats[j].Height
	})

	// 准备数据点
	qnPts := make(plotter.XYs, 0)
	csPts := make(plotter.XYs, 0)
	bpPts := make(plotter.XYs, 0)

	for _, s := range stats {
		if s.Err != nil {
			fmt.Printf("Error: %s\n", s.Err)
			continue
		}
		x := float64(s.Height)
		y := float64(s.Delay)
		if s.Name == "quicknode" {
			qnPts = append(qnPts, plotter.XY{X: x, Y: y})
		} else if s.Name == "blockdaemon-new" {
			csPts = append(csPts, plotter.XY{X: x, Y: y})
		} else if s.Name == "blockdaemon-old" {
			bpPts = append(bpPts, plotter.XY{X: x, Y: y})
		}
	}

	p := plot.New()
	p.Title.Text = "Delay Comparison"
	p.X.Label.Text = "Block Height"
	p.Y.Label.Text = "Delay (ms)"

	err := plotutil.AddLinePoints(p,
		"quicknode", qnPts,
		"blockdaemon-new", csPts,
		"blockdaemon-old", bpPts,
	)
	if err != nil {
		panic(err)
	}

	p.Legend.Top = true
	p.Legend.XOffs = -10
	p.Legend.YOffs = -10

	if err := p.Save(16*vg.Inch, 8*vg.Inch, "delay_comparison.png"); err != nil {
		panic(err)
	}
}
