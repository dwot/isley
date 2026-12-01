// Command watering-backtest runs the watering detector (service.DetectRises)
// over the soil-moisture history already in an Isley database and compares
// what it finds with the waterings and feedings that were logged. It only
// reads. Use it to tune the detector's defaults on real data.
//
// It connects like Isley does (ISLEY_DB_DRIVER, ISLEY_DB_HOST, ... or
// ISLEY_DB_FILE) and never migrates. Point it at a copy of a database, not
// a live one, if you can.
//
//	go run ./cmd/watering-backtest -days 60            # one run, per plant
//	go run ./cmd/watering-backtest -days 60 -sweep     # compare tunings
//	go run ./cmd/watering-backtest -min-rise 6 -window 90m -v
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"isley/chrono"
	"isley/config"
	"isley/handlers"
	"isley/logger"
	"isley/model"
	"isley/service"
)

// instance is the instance's time zone; times print in it, as in Isley.
var instance = time.UTC

// probe is a soil-moisture sensor linked to a plant.
type probe struct {
	sensorID int
	sensor   string
	plantID  int
	plant    string
	readings []service.MoistureReading
	logged   []service.ActivityEntry
	// The plant was growing from alive to until (zero: still growing).
	// The live detector only watches growing plants, so rises outside
	// this span don't count.
	alive, until time.Time
}

func (p *probe) growing(at time.Time) bool {
	return !at.Before(p.alive) && (p.until.IsZero() || at.Before(p.until))
}

func main() {
	days := flag.Int("days", 60, "how many days of history to replay")
	minRise := flag.Float64("min-rise", 0, "points a rise must reach (0 = default)")
	window := flag.Duration("window", 0, "how far back a rise looks for its low (0 = default)")
	cooldown := flag.Duration("cooldown", 0, "rises closer than this are one watering (0 = default)")
	bucket := flag.Duration("bucket", 0, "averaging step (0 = default)")
	match := flag.Duration("match", 12*time.Hour, "a rise and a logged activity this close are the same watering")
	sweep := flag.Bool("sweep", false, "compare a grid of min-rise and window settings")
	verbose := flag.Bool("v", false, "list every rise and logged activity")
	flag.Parse()

	logger.InitLogger()
	model.InitDB()
	db, err := model.GetDB()
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()

	store := config.NewStore()
	handlers.LoadSettings(db, store)
	dialect := service.SQLite
	if model.IsPostgres() {
		dialect = service.Postgres
	}
	svc, err := service.New(service.Deps{
		DB: db, Dialect: dialect, Clock: chrono.System(),
		Zones: chrono.NewUTCZones(store.Timezone), Store: store,
	})
	if err != nil {
		log.Fatalf("services: %v", err)
	}
	instance = svc.TimeZones().Instance()

	ctx := context.Background()
	to := time.Now()
	from := to.Add(-time.Duration(*days) * 24 * time.Hour)
	probes, err := loadProbes(ctx, db, svc, from, to)
	if err != nil {
		log.Fatalf("load: %v", err)
	}
	if len(probes) == 0 {
		fmt.Println("No soil-moisture probes are linked to plants.")
		return
	}
	readings := 0
	for _, p := range probes {
		readings += len(p.readings)
	}
	fmt.Printf("%d probe/plant links, %d readings, %s to %s\n\n", len(probes), readings,
		from.Format("2006-01-02"), to.Format("2006-01-02"))

	base := service.DetectorConfig{MinRise: *minRise, Window: *window, Cooldown: *cooldown, Bucket: *bucket}
	if *sweep {
		runSweep(probes, base, *match)
		return
	}
	cfg := base
	if cfg.MinRise == 0 {
		cfg.MinRise = service.DefaultDetectorConfig().MinRise
	}
	report(probes, cfg, *match, *verbose, os.Stdout)
}

func loadProbes(ctx context.Context, db *sql.DB, svc *service.Services, from, to time.Time) ([]*probe, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT s.id, s.name, p.id, p.name
		FROM plant_sensor ps
		JOIN sensors s ON s.id = ps.sensor_id
		JOIN plant p ON p.id = ps.plant_id
		WHERE s.type LIKE 'Soil.%' OR (s.type LIKE 'SoilEC.%' AND s.type LIKE '%.Moisture')
		ORDER BY p.name, s.id`)
	if err != nil {
		return nil, err
	}
	var probes []*probe
	for rows.Next() {
		p := &probe{}
		if err := rows.Scan(&p.sensorID, &p.sensor, &p.plantID, &p.plant); err != nil {
			rows.Close()
			return nil, err
		}
		probes = append(probes, p)
	}
	rows.Close()

	cache := map[int][]service.MoistureReading{}
	for _, p := range probes {
		if r, ok := cache[p.sensorID]; ok {
			p.readings = r
		} else {
			after := 0
			for {
				points, more, err := svc.Sensors.Raw(ctx, p.sensorID, from, to, after, service.MaxRawPoints)
				if err != nil {
					return nil, fmt.Errorf("sensor %d: %w", p.sensorID, err)
				}
				for _, pt := range points {
					p.readings = append(p.readings, service.MoistureReading{At: pt.At, Value: pt.Value})
				}
				if !more || len(points) == 0 {
					break
				}
				after = points[len(points)-1].ID
			}
			cache[p.sensorID] = p.readings
		}
		plant, err := svc.Plants.Get(ctx, p.plantID)
		if err != nil {
			return nil, fmt.Errorf("plant %d: %w", p.plantID, err)
		}
		p.alive = plant.StartedAt
		if plant.HarvestedAt != nil {
			p.until = *plant.HarvestedAt
		}
		fromDay, toDay := chrono.DateOf(from, time.UTC), chrono.DateOf(to, time.UTC)
		entries, _, err := svc.Activities.Log(ctx, service.ActivityFilter{PlantID: p.plantID, From: &fromDay, To: &toDay, Order: service.OldestFirst})
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.IsWatering || e.IsFeeding {
				p.logged = append(p.logged, e)
			}
		}
	}
	return probes, nil
}

type result struct {
	rises, matchedRises, logged, caught int
	offsets                             []float64 // minutes between a matched rise and its log
	groups                              int       // rises after grouping across plants (30 min)
	perPlant                            map[string][2]int
}

func evaluate(probes []*probe, cfg service.DetectorConfig, match time.Duration, out func(p *probe, rises []service.MoistureRise)) result {
	res := result{perPlant: map[string][2]int{}}
	var all []time.Time
	for _, p := range probes {
		var rises []service.MoistureRise
		for _, r := range service.DetectRises(p.readings, cfg) {
			if p.growing(r.At) {
				rises = append(rises, r)
			}
		}
		if out != nil {
			out(p, rises)
		}
		res.rises += len(rises)
		res.logged += len(p.logged)
		for _, r := range rises {
			all = append(all, r.At)
			best := math.Inf(1)
			for _, l := range p.logged {
				d := math.Abs(l.At.Sub(r.At).Minutes())
				if d <= match.Minutes() && d < best {
					best = d
				}
			}
			if !math.IsInf(best, 1) {
				res.matchedRises++
				res.offsets = append(res.offsets, best)
			}
		}
		for _, l := range p.logged {
			for _, r := range rises {
				if math.Abs(l.At.Sub(r.At).Minutes()) <= match.Minutes() {
					res.caught++
					break
				}
			}
		}
		c := res.perPlant[p.plant]
		res.perPlant[p.plant] = [2]int{c[0] + len(rises), c[1] + len(p.logged)}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Before(all[j]) })
	for i, at := range all {
		if i == 0 || at.Sub(all[i-1]) > 30*time.Minute {
			res.groups++
		}
	}
	return res
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)/2]
}

func report(probes []*probe, cfg service.DetectorConfig, match time.Duration, verbose bool, w *os.File) {
	full := cfg
	d := service.DefaultDetectorConfig()
	if full.Window == 0 {
		full.Window = d.Window
	}
	if full.Cooldown == 0 {
		full.Cooldown = d.Cooldown
	}
	if full.Bucket == 0 {
		full.Bucket = d.Bucket
	}
	fmt.Fprintf(w, "min-rise %.1f, window %s, cooldown %s, bucket %s, match ±%s\n\n", full.MinRise, full.Window, full.Cooldown, full.Bucket, match)

	res := evaluate(probes, cfg, match, func(p *probe, rises []service.MoistureRise) {
		if !verbose {
			return
		}
		fmt.Fprintf(w, "%s (probe %q, %d readings)\n", p.plant, p.sensor, len(p.readings))
		type line struct {
			at   time.Time
			text string
		}
		var lines []line
		for _, r := range rises {
			tag := "  unlogged"
			for _, l := range p.logged {
				if math.Abs(l.At.Sub(r.At).Minutes()) <= match.Minutes() {
					tag = fmt.Sprintf("  = %s %s (%+.0f min)", l.Type.Name, l.At.In(instance).Format("01-02 15:04"), l.At.Sub(r.At).Minutes())
					break
				}
			}
			lines = append(lines, line{r.At, fmt.Sprintf("  RISE   %s  %5.1f -> %5.1f (+%4.1f)%s", r.At.In(instance).Format("01-02 15:04"), r.Before, r.After, r.Rise(), tag)})
		}
		for _, l := range p.logged {
			caught := false
			for _, r := range rises {
				if math.Abs(l.At.Sub(r.At).Minutes()) <= match.Minutes() {
					caught = true
					break
				}
			}
			if !caught {
				lines = append(lines, line{l.At, fmt.Sprintf("  LOGGED %s  %s, no rise found", l.At.In(instance).Format("01-02 15:04"), l.Type.Name)})
			}
		}
		sort.Slice(lines, func(i, j int) bool { return lines[i].at.Before(lines[j].at) })
		for _, l := range lines {
			fmt.Fprintln(w, l.text)
		}
		fmt.Fprintln(w)
	})

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "PLANT\tRISES\tLOGGED")
	names := make([]string, 0, len(res.perPlant))
	for n := range res.perPlant {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(tw, "%s\t%d\t%d\n", n, res.perPlant[n][0], res.perPlant[n][1])
	}
	tw.Flush()
	fmt.Fprintf(w, "\n%d rises (%d suggestions after grouping plants watered within 30 min)\n", res.rises, res.groups)
	fmt.Fprintf(w, "%d of the rises match a logged watering/feeding; median offset %.0f min\n", res.matchedRises, median(res.offsets))
	fmt.Fprintf(w, "%d of %d logged waterings/feedings have a rise\n", res.caught, res.logged)
}

func runSweep(probes []*probe, base service.DetectorConfig, match time.Duration) {
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "min-rise\twindow\trises\tsuggestions\tmatch a log\tlogs caught\tmedian offset\t")
	for _, w := range []time.Duration{30 * time.Minute, 60 * time.Minute, 120 * time.Minute, 240 * time.Minute} {
		for _, m := range []float64{4, 5, 6, 8, 10, 12} {
			cfg := base
			cfg.MinRise, cfg.Window = m, w
			r := evaluate(probes, cfg, match, nil)
			fmt.Fprintf(tw, "%.0f\t%s\t%d\t%d\t%d\t%d/%d\t%s\t\n", m, strings.TrimSuffix(w.String(), "0s"), r.rises, r.groups, r.matchedRises, r.caught, r.logged, fmtMinutes(median(r.offsets)))
		}
	}
	tw.Flush()
}

func fmtMinutes(m float64) string {
	if math.IsNaN(m) {
		return "-"
	}
	return fmt.Sprintf("%.0f min", m)
}
