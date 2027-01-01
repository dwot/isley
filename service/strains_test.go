package service_test

import (
	"context"
	"database/sql"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/service"
	"isley/tests/testutil"
)

// strainFamily is:
//
//	Grandparent A     Grandparent B
//	        \         /
//	       Parent Cross
//	            |
//	     Child Phenotype  ← also "Mystery", a parent with no strain
//
// plus Sibling Phenotype (Grandparent A only).
type strainFamily struct {
	breeder                int
	grandA, grandB, parent int
	child, sibling         int
}

func seedStrainFamily(t *testing.T, db *sql.DB) strainFamily {
	t.Helper()
	f := strainFamily{breeder: testutil.SeedBreeder(t, db, "Acme Genetics")}
	f.grandA = testutil.SeedStrain(t, db, f.breeder, "Grandparent A")
	f.grandB = testutil.SeedStrain(t, db, f.breeder, "Grandparent B")
	f.parent = testutil.SeedStrain(t, db, f.breeder, "Parent Cross")
	f.child = testutil.SeedStrain(t, db, f.breeder, "Child Phenotype")
	f.sibling = testutil.SeedStrain(t, db, f.breeder, "Sibling Phenotype")
	link := func(strain int, name string, parent *int) {
		testutil.MustExec(t, db,
			"INSERT INTO strain_lineage (strain_id, parent_name, parent_strain_id) VALUES ($1, $2, $3)", strain, name, parent)
	}
	link(f.parent, "Grandparent B", &f.grandB)
	link(f.parent, "Grandparent A", &f.grandA)
	link(f.child, "Parent Cross", &f.parent)
	link(f.child, "Mystery", nil)
	link(f.sibling, "Grandparent A", &f.grandA)
	return f
}

func TestStrains(t *testing.T) {
	t.Parallel()
	db := testutil.NewTestDB(t)
	checkStrains(t, testutil.NewServices(t, db), db)
}

func checkStrains(t *testing.T, svc *service.Services, db *sql.DB) {
	ctx := context.Background()
	f := seedStrainFamily(t, db)

	// Parents come by name, linked where there is a strain.
	child, err := svc.Strains.Get(ctx, f.child)
	require.NoError(t, err)
	require.Len(t, child.Parents, 2)
	assert.Equal(t, "Mystery", child.Parents[0].ParentName)
	assert.Nil(t, child.Parents[0].Parent)
	assert.Equal(t, &service.Ref{ID: f.parent, Name: "Parent Cross"}, child.Parents[1].Parent)
	assert.Equal(t, service.Ref{ID: f.breeder, Name: "Acme Genetics"}, child.Breeder)

	tree, err := svc.Strains.Ancestry(ctx, f.child)
	require.NoError(t, err)
	require.Len(t, tree, 2)
	cross := tree[1]
	require.Len(t, cross.Parents, 2)
	assert.Equal(t, "Grandparent A", cross.Parents[0].ParentName)
	assert.Empty(t, cross.Parents[0].Parents)

	ds, err := svc.Strains.Descendants(ctx, f.grandA)
	require.NoError(t, err)
	require.Len(t, ds, 2)
	assert.Equal(t, "Parent Cross", ds[0].Name)
	assert.Equal(t, []string{"Grandparent B"}, ds[0].OtherParents)
	assert.Equal(t, "Sibling Phenotype", ds[1].Name)
	assert.Empty(t, ds[1].OtherParents)

	// A parent can't be the strain itself or one of its descendants.
	_, err = svc.Strains.AddParent(ctx, f.grandA, service.ParentInput{StrainID: &f.child})
	assert.True(t, service.IsKind(err, service.KindConflict), "%v", err)
	_, err = svc.Strains.SetLineage(ctx, f.parent, []service.ParentInput{{StrainID: &f.parent}})
	assert.True(t, service.IsKind(err, service.KindConflict), "%v", err)

	// A linked parent's name defaults to the strain's.
	entries, err := svc.Strains.SetLineage(ctx, f.sibling, []service.ParentInput{{StrainID: &f.grandB}, {Name: "Landrace"}})
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, "Grandparent B", entries[0].ParentName)
	assert.Equal(t, "Landrace", entries[1].ParentName)
	_, err = svc.Strains.SetLineage(ctx, f.sibling, []service.ParentInput{{Name: "ok"}, {Name: ""}})
	e, ok := service.AsError(err)
	require.True(t, ok, "%v", err)
	assert.Contains(t, e.Fields, "parents[1].name")

	// Creating with a breeder name reuses the breeder, ignoring case.
	cycle := 63
	st, err := svc.Strains.Create(ctx, service.StrainInput{
		Name: " Blue Dream ", BreederName: "acme genetics", IndicaPct: 40, SativaPct: 60,
		SeedCount: 5, CycleTimeDays: &cycle, URL: "www.example.com/blue",
	})
	require.NoError(t, err)
	assert.Equal(t, "Blue Dream", st.Name)
	assert.Equal(t, f.breeder, st.Breeder.ID)
	assert.Equal(t, "https://www.example.com/blue", st.URL)
	assert.Equal(t, 63, *st.CycleTimeDays)
	assert.Empty(t, st.Parents)

	_, err = svc.Strains.Create(ctx, service.StrainInput{Name: "x", BreederID: f.breeder, IndicaPct: 70, SativaPct: 70, SeedCount: -1, URL: "javascript:alert(1)"})
	e, ok = service.AsError(err)
	require.True(t, ok, "%v", err)
	assert.Contains(t, e.Fields, "sativa_pct")
	assert.Contains(t, e.Fields, "seed_count")
	assert.Contains(t, e.Fields, "url")
	_, err = svc.Strains.Create(ctx, service.StrainInput{Name: "x", BreederID: 9999, IndicaPct: 50, SativaPct: 50})
	e, ok = service.AsError(err)
	require.True(t, ok, "%v", err)
	assert.Contains(t, e.Fields, "breeder_id")

	// Patch leaves what isn't set.
	desc := "dense buds"
	st, err = svc.Strains.Update(ctx, st.ID, service.StrainUpdate{Description: service.Put(&desc), BreederName: "New Co"})
	require.NoError(t, err)
	assert.Equal(t, "dense buds", st.Description)
	assert.Equal(t, 40, st.IndicaPct)
	assert.Equal(t, "New Co", st.Breeder.Name)

	// Lists: by name, filtered.
	testutil.MustExec(t, db, "UPDATE strain SET seed_count = 0 WHERE breeder_id = $1", f.breeder)
	inStock := true
	list, total, err := svc.Strains.List(ctx, service.StrainFilter{InStock: &inStock})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	assert.Equal(t, "Blue Dream", list[0].Name)
	list, total, err = svc.Strains.List(ctx, service.StrainFilter{Query: "PHENO", Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, list, 1)
	assert.Equal(t, "Child Phenotype", list[0].Name)

	// Seed counts move by delta, together, and never below zero.
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Strains.AdjustSeeds(ctx, st.ID, -1)
			assert.NoError(t, err)
		}()
	}
	wg.Wait()
	st, err = svc.Strains.Get(ctx, st.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, st.SeedCount)
	_, err = svc.Strains.AdjustSeeds(ctx, st.ID, -2)
	assert.True(t, service.IsKind(err, service.KindConflict), "%v", err)

	// A strain with plants can't go; one without takes its lineage with it
	// and leaves its descendants' entries unlinked.
	zone := testutil.SeedZone(t, db, "Tent")
	testutil.SeedPlant(t, db, "P", f.grandB, zone)
	assert.True(t, service.IsKind(svc.Strains.Delete(ctx, f.grandB), service.KindConflict))
	require.NoError(t, svc.Strains.Delete(ctx, f.parent))
	child, err = svc.Strains.Get(ctx, f.child)
	require.NoError(t, err)
	assert.Equal(t, "Parent Cross", child.Parents[1].ParentName)
	assert.Nil(t, child.Parents[1].Parent)
	var n int
	require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM strain_lineage WHERE strain_id = $1", f.parent).Scan(&n))
	assert.Zero(t, n)
	assert.True(t, service.IsKind(svc.Strains.Delete(ctx, f.parent), service.KindNotFound))
}

// A cycle already in the data (from an import or an old version) is shown
// once, not followed forever.
func TestStrains_AncestryStopsAtCycles(t *testing.T) {
	t.Parallel()
	db := testutil.NewTestDB(t)
	svc := testutil.NewServices(t, db)
	f := seedStrainFamily(t, db)
	testutil.MustExec(t, db,
		"INSERT INTO strain_lineage (strain_id, parent_name, parent_strain_id) VALUES ($1, 'Cycle', $2)", f.grandA, f.child)

	done := make(chan []service.AncestryNode)
	go func() {
		tree, err := svc.Strains.Ancestry(context.Background(), f.child)
		assert.NoError(t, err)
		done <- tree
	}()
	select {
	case tree := <-done:
		require.Len(t, tree, 2)
	case <-time.After(5 * time.Second):
		t.Fatal("Ancestry did not finish; it followed the cycle")
	}
}

func TestBreeders(t *testing.T) {
	t.Parallel()
	db := testutil.NewTestDB(t)
	checkBreeders(t, testutil.NewServices(t, db), db)
}

func checkBreeders(t *testing.T, svc *service.Services, db *sql.DB) {
	ctx := context.Background()
	f := seedStrainFamily(t, db)

	b, err := svc.Breeders.Create(ctx, "  Zeta Seeds ")
	require.NoError(t, err)
	assert.Equal(t, "Zeta Seeds", b.Name)
	_, err = svc.Breeders.Create(ctx, "ZETA SEEDS")
	assert.True(t, service.IsKind(err, service.KindConflict))
	_, err = svc.Breeders.Rename(ctx, b.ID, "acme genetics")
	assert.True(t, service.IsKind(err, service.KindConflict))
	_, err = svc.Breeders.Rename(ctx, 9999, "x")
	assert.True(t, service.IsKind(err, service.KindNotFound))

	list, total, err := svc.Breeders.List(ctx, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Equal(t, "Acme Genetics", list[0].Name)
	assert.Equal(t, 5, list[0].StrainCount)

	// The API's delete refuses a breeder with strains; the settings page's
	// takes everything with it.
	assert.True(t, service.IsKind(svc.Breeders.Delete(ctx, f.breeder), service.KindConflict))
	require.NoError(t, svc.Breeders.Delete(ctx, b.ID))

	plant := testutil.SeedPlant(t, db, "P", f.child, testutil.SeedZone(t, db, "Tent"))
	require.NoError(t, svc.Breeders.DeleteWithEverything(ctx, f.breeder))
	for table, want := range map[string]int{"breeder": 0, "strain": 0, "strain_lineage": 0, "plant": 0} {
		var n int
		require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM "+table).Scan(&n))
		assert.Equal(t, want, n, table)
	}
	_, err = svc.Plants.Get(ctx, plant)
	assert.True(t, service.IsKind(err, service.KindNotFound))
}

// TestStrains_Feminized: a new strain is feminized unless it says otherwise,
// an update can change it (cleared means feminized again), and the list
// filters on it.
func TestStrains_Feminized(t *testing.T) {
	t.Parallel()
	db := testutil.NewTestDB(t)
	checkStrainFeminized(t, testutil.NewServices(t, db), db)
}

func checkStrainFeminized(t *testing.T, svc *service.Services, db *sql.DB) {
	ctx := context.Background()
	breeder := testutil.SeedBreeder(t, db, "Fem Genetics")
	// A strain from before migration 030 picks up the column default.
	seeded := testutil.SeedStrain(t, db, breeder, "Old Strain")
	st, err := svc.Strains.Get(ctx, seeded)
	require.NoError(t, err)
	assert.True(t, st.Feminized, "existing strains default to feminized")

	fem, err := svc.Strains.Create(ctx, service.StrainInput{Name: "Default Fem", BreederID: breeder, IndicaPct: 50, SativaPct: 50})
	require.NoError(t, err)
	assert.True(t, fem.Feminized, "a new strain is feminized unless it says otherwise")

	no := false
	reg, err := svc.Strains.Create(ctx, service.StrainInput{Name: "A Regular", BreederID: breeder, IndicaPct: 50, SativaPct: 50, Feminized: &no})
	require.NoError(t, err)
	assert.False(t, reg.Feminized)

	list, total, err := svc.Strains.List(ctx, service.StrainFilter{Feminized: &no})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	assert.Equal(t, "A Regular", list[0].Name)
	yes := true
	_, total, err = svc.Strains.List(ctx, service.StrainFilter{Feminized: &yes})
	require.NoError(t, err)
	assert.Equal(t, 2, total)

	upd, err := svc.Strains.Update(ctx, fem.ID, service.StrainUpdate{Feminized: service.Put(&no)})
	require.NoError(t, err)
	assert.False(t, upd.Feminized)
	three := 3
	upd, err = svc.Strains.Update(ctx, fem.ID, service.StrainUpdate{SeedCount: service.Put(&three)})
	require.NoError(t, err)
	assert.False(t, upd.Feminized, "an update that doesn't mention it keeps it")
	upd, err = svc.Strains.Update(ctx, fem.ID, service.StrainUpdate{Feminized: service.Patch[bool]{Set: true}})
	require.NoError(t, err)
	assert.True(t, upd.Feminized, "cleared means feminized again")
}

// TestStrains_FloweringType: autoflower and flowering_type stay in step
// whichever of them a caller uses, and the list filters on the type.
func TestStrains_FloweringType(t *testing.T) {
	t.Parallel()
	db := testutil.NewTestDB(t)
	checkStrainFloweringType(t, testutil.NewServices(t, db), db)
}

func checkStrainFloweringType(t *testing.T, svc *service.Services, db *sql.DB) {
	ctx := context.Background()
	breeder := testutil.SeedBreeder(t, db, "Type Genetics")
	// Strains from before migration 034 only have the autoflower flag.
	oldPhoto := testutil.SeedStrain(t, db, breeder, "Old Photo")
	oldAuto := testutil.SeedStrain(t, db, breeder, "Old Auto")
	exec(t, db, "UPDATE strain SET autoflower = 0 WHERE id = $1", oldPhoto)
	exec(t, db, "UPDATE strain SET autoflower = 1 WHERE id = $1", oldAuto)

	is := func(want string, st service.Strain, err error) {
		t.Helper()
		require.NoError(t, err)
		assert.Equal(t, want, st.FloweringType)
		assert.Equal(t, want == service.FloweringAuto, st.Autoflower)
	}
	st, err := svc.Strains.Get(ctx, oldPhoto)
	is("photoperiod", st, err)
	st, err = svc.Strains.Get(ctx, oldAuto)
	is("auto", st, err)

	in := service.StrainInput{Name: "New", BreederID: breeder, IndicaPct: 50, SativaPct: 50}
	st, err = svc.Strains.Create(ctx, in)
	is("photoperiod", st, err)
	in.Name, in.Autoflower = "New Auto", true
	st, err = svc.Strains.Create(ctx, in)
	is("auto", st, err)
	in.Name, in.FloweringType = "Clash", "fast"
	_, err = svc.Strains.Create(ctx, in)
	assert.True(t, service.IsKind(err, service.KindInvalid), "autoflower contradicts fast")
	in.Name, in.Autoflower = "Fast", false
	fast, err := svc.Strains.Create(ctx, in)
	is("fast", fast, err)

	update := func(u service.StrainUpdate) (service.Strain, error) { return svc.Strains.Update(ctx, fast.ID, u) }
	yes, no, seeds := true, false, 3
	auto, photo, odd := "auto", "photoperiod", "ruderalis"
	st, err = update(service.StrainUpdate{SeedCount: service.Put(&seeds)})
	is("fast", st, err)
	st, err = update(service.StrainUpdate{Autoflower: service.Put(&no)})
	is("fast", st, err)
	names := func(kind string) []string {
		list, total, err := svc.Strains.List(ctx, service.StrainFilter{FloweringType: kind})
		require.NoError(t, err)
		require.Len(t, list, total)
		var out []string
		for _, s := range list {
			out = append(out, s.Name)
		}
		return out
	}
	assert.Equal(t, []string{"Fast"}, names("fast"))
	assert.Equal(t, []string{"New Auto", "Old Auto"}, names("auto"))
	assert.Equal(t, []string{"New", "Old Photo"}, names("photoperiod"))
	_, _, err = svc.Strains.List(ctx, service.StrainFilter{FloweringType: odd})
	assert.True(t, service.IsKind(err, service.KindInvalid))

	st, err = update(service.StrainUpdate{Autoflower: service.Put(&yes)})
	is("auto", st, err)
	st, err = update(service.StrainUpdate{Autoflower: service.Put(&no)})
	is("photoperiod", st, err)
	st, err = update(service.StrainUpdate{FloweringType: service.Put(&auto)})
	is("auto", st, err)
	_, err = update(service.StrainUpdate{FloweringType: service.Put(&photo), Autoflower: service.Put(&yes)})
	assert.True(t, service.IsKind(err, service.KindInvalid))
	_, err = update(service.StrainUpdate{FloweringType: service.Put(&odd)})
	assert.True(t, service.IsKind(err, service.KindInvalid))
	st, err = update(service.StrainUpdate{FloweringType: service.Patch[string]{Set: true}})
	is("photoperiod", st, err)
}

// TestStrains_Cannabinoids: THC and CBD are optional ranges, and the list
// keeps the strains that overlap the range asked for.
func TestStrains_Cannabinoids(t *testing.T) {
	t.Parallel()
	db := testutil.NewTestDB(t)
	checkStrainCannabinoids(t, testutil.NewServices(t, db), db)
}

func checkStrainCannabinoids(t *testing.T, svc *service.Services, db *sql.DB) {
	ctx := context.Background()
	breeder := testutil.SeedBreeder(t, db, "Percent Genetics")
	p := func(f float64) *float64 { return &f }
	create := func(name string, thc, cbd service.PercentRange) (service.Strain, error) {
		return svc.Strains.Create(ctx, service.StrainInput{Name: name, BreederID: breeder, IndicaPct: 50, SativaPct: 50, THC: thc, CBD: cbd})
	}
	unknown, err := create("Unknown", service.PercentRange{}, service.PercentRange{})
	require.NoError(t, err)
	assert.Equal(t, service.PercentRange{}, unknown.THC)
	strong, err := create("Strong", service.PercentRange{Min: p(22.554), Max: p(28)}, service.PercentRange{Max: p(0)})
	require.NoError(t, err)
	assert.Equal(t, service.PercentRange{Min: p(22.55), Max: p(28)}, strong.THC, "two decimals")
	assert.Equal(t, service.PercentRange{Max: p(0)}, strong.CBD, "0 is a figure, not unknown")
	_, err = create("Mild", service.PercentRange{Min: p(8)}, service.PercentRange{Min: p(10), Max: p(12)})
	require.NoError(t, err)

	for _, bad := range []service.PercentRange{{Min: p(-1)}, {Max: p(101)}, {Min: p(math.NaN())}, {Min: p(20), Max: p(10)}} {
		_, err := create("Bad", bad, service.PercentRange{})
		assert.True(t, service.IsKind(err, service.KindInvalid))
		_, _, err = svc.Strains.List(ctx, service.StrainFilter{CBD: bad})
		assert.True(t, service.IsKind(err, service.KindInvalid))
	}

	names := func(f service.StrainFilter) []string {
		list, total, err := svc.Strains.List(ctx, f)
		require.NoError(t, err)
		require.Len(t, list, total)
		out := []string{}
		for _, s := range list {
			out = append(out, s.Name)
		}
		return out
	}
	assert.Equal(t, []string{"Mild", "Strong", "Unknown"}, names(service.StrainFilter{}))
	assert.Equal(t, []string{"Strong"}, names(service.StrainFilter{THC: service.PercentRange{Min: p(25)}}))
	assert.Equal(t, []string{"Mild"}, names(service.StrainFilter{THC: service.PercentRange{Max: p(22)}}))
	assert.Equal(t, []string{"Mild", "Strong"}, names(service.StrainFilter{THC: service.PercentRange{Min: p(8), Max: p(23)}}))
	assert.Equal(t, []string{"Strong"}, names(service.StrainFilter{CBD: service.PercentRange{Max: p(1)}}))
	assert.Empty(t, names(service.StrainFilter{THC: service.PercentRange{Min: p(10), Max: p(20)}}))

	upd, err := svc.Strains.Update(ctx, strong.ID, service.StrainUpdate{THCMin: service.Patch[float64]{Set: true}, CBDMax: service.Put(p(0.5))})
	require.NoError(t, err)
	assert.Equal(t, service.PercentRange{Max: p(28)}, upd.THC, "null clears one bound, the other stays")
	assert.Equal(t, service.PercentRange{Max: p(0.5)}, upd.CBD)
	_, err = svc.Strains.Update(ctx, strong.ID, service.StrainUpdate{THCMin: service.Put(p(30))})
	assert.True(t, service.IsKind(err, service.KindInvalid), "checked against the bound on record")
}

// TestStrains_ImportCannadbGenetics: an import fills in THC and CBD where
// CannaDB has them; importing again leaves alone what CannaDB doesn't know.
func TestStrains_ImportCannadbGenetics(t *testing.T) {
	t.Parallel()
	db := testutil.NewTestDB(t)
	checkImportCannadbGenetics(t, testutil.NewServices(t, db))
}

func checkImportCannadbGenetics(t *testing.T, svc *service.Services) {
	ctx := context.Background()
	p := func(f float64) *float64 { return &f }
	in := service.CannadbStrain{URI: "at://did/org.cannadb.strain/x", Name: "Imported", IndicaPct: 50, SativaPct: 50,
		THC: service.PercentRange{Min: p(20), Max: p(24.5)}}
	st, err := svc.Strains.ImportCannadb(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, in.THC, st.THC)
	assert.Equal(t, service.PercentRange{}, st.CBD)

	fast := service.FloweringFast
	_, err = svc.Strains.Update(ctx, st.ID, service.StrainUpdate{FloweringType: service.Put(&fast), CBDMin: service.Put(p(1))})
	require.NoError(t, err)
	in.THC = service.PercentRange{Max: p(26)}
	st, err = svc.Strains.ImportCannadb(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, in.THC, st.THC, "CannaDB's figure replaces the old one whole")
	assert.Equal(t, service.PercentRange{Min: p(1)}, st.CBD, "kept")
	assert.Equal(t, service.FloweringFast, st.FloweringType, "kept")

	in.Autoflower = true
	st, err = svc.Strains.ImportCannadb(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, service.FloweringAuto, st.FloweringType)
	in.Autoflower = false
	st, err = svc.Strains.ImportCannadb(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, service.FloweringPhotoperiod, st.FloweringType)
}
