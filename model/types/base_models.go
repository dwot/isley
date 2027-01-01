package types

import (
	"strconv"
	"time"
)

type PlantActivity struct {
	ID           uint          `json:"id"`
	Name         string        `json:"name"`
	Note         string        `json:"note"`
	Date         time.Time     `json:"date"`
	ActivityId   int           `json:"activity_id"`
	IsWatering   bool          `json:"is_watering"`
	IsFeeding    bool          `json:"is_feeding"`
	Measurements []Measurement `json:"measurements"`
}

type Activity struct {
	ID         int                  `json:"id"`
	Name       string               `json:"name"`
	IsWatering bool                 `json:"is_watering"`
	IsFeeding  bool                 `json:"is_feeding"`
	Metrics    []ActivityMetricLink `json:"metrics"`
}

type ActivityMetricLink struct {
	MetricID int  `json:"metric_id"`
	Required bool `json:"required"`
}

type Breeder struct {
	ID               int    `json:"id"`
	Name             string `json:"name"`
	CannadbURI       string `json:"cannadb_uri,omitempty"`
	CannadbIndexedAt string `json:"cannadb_indexed_at,omitempty"`
}

type Measurement struct {
	ID       uint      `json:"id"`
	MetricID int       `json:"metric_id"`
	Name     string    `json:"name"`
	Value    float64   `json:"value"`
	Date     time.Time `json:"date"`
}

type Metric struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Unit string `json:"unit"`
}

type Plant struct {
	ID             uint                 `json:"id"`
	Name           string               `json:"name"`
	Description    string               `json:"description"`
	Status         string               `json:"status"`
	StatusID       int                  `json:"status_id"`
	StrainName     string               `json:"strain_name"`
	StrainID       int                  `json:"strain_id"`
	BreederName    string               `json:"breeder_name"`
	ZoneName       string               `json:"zone_name"`
	ZoneID         int                  `json:"zone_id"`
	CurrentDay     int                  `json:"current_day"`
	CurrentWeek    int                  `json:"current_week"`
	CurrentHeight  string               `json:"current_height"`
	HeightDate     time.Time            `json:"height_date"`
	LastWaterDate  time.Time            `json:"last_water_date"`
	LastFeedDate   time.Time            `json:"last_feed_date"`
	Measurements   []Measurement        `json:"measurements"`
	Activities     []PlantActivity      `json:"activities"`
	StatusHistory  []Status             `json:"status_history"`
	Sensors        []SensorDataResponse `json:"sensors"`
	LatestImage    PlantImage           `json:"latest_image"`
	Images         []PlantImage         `json:"images"`
	IsClone        bool                 `json:"is_clone"`
	StartDT        time.Time            `json:"start_dt"`
	HarvestWeight  float64              `json:"harvest_weight"`
	HarvestDate    time.Time            `json:"harvest_date"`
	CycleTime      int                  `json:"cycle_time"`
	StrainUrl      string               `json:"strain_url"`
	EstHarvestDate time.Time            `json:"est_harvest_date"`
	Autoflower     bool                 `json:"autoflower"`
	FloweringType  string               `json:"flowering_type"`
	ParentID       uint                 `json:"parent_id"`
	ParentName     string               `json:"parent_name"`
	// StageDays maps a status name to the days spent in it; GrowDays is the
	// timeline's total. Both come from service.PlantDetail.
	StageDays map[string]int `json:"stage_days"`
	GrowDays  int            `json:"grow_days"`
}

// PlantImage represents the structure of the plant_images table
type PlantImage struct {
	ID               uint      `json:"id" gorm:"primaryKey"`
	PlantID          uint      `json:"plant_id" gorm:"not null"`
	ImagePath        string    `json:"image_path" gorm:"not null"`
	ImageDescription string    `json:"image_description" gorm:"not null"`
	ImageOrder       int       `json:"image_order" gorm:"not null"`
	ImageDate        time.Time `json:"image_date" gorm:"not null;default:CURRENT_TIMESTAMP"`
	CreatedAt        time.Time `json:"created_at" gorm:"not null;default:CURRENT_TIMESTAMP"`
	UpdatedAt        time.Time `json:"updated_at" gorm:"not null;default:CURRENT_TIMESTAMP"`
}

type PlantListResponse struct {
	ID                    int       `json:"id"`
	Name                  string    `json:"name"`
	Description           string    `json:"description"`
	Clone                 bool      `json:"clone"`
	StrainName            string    `json:"strain_name"`
	BreederName           string    `json:"breeder_name"`
	ZoneName              string    `json:"zone_name"`
	StartDT               string    `json:"start_dt"`
	CurrentWeek           int       `json:"current_week"`
	CurrentDay            int       `json:"current_day"`
	DaysSinceLastWatering int       `json:"days_since_last_watering"`
	DaysSinceLastFeeding  int       `json:"days_since_last_feeding"`
	FloweringDays         *int      `json:"flowering_days,omitempty"` // nil if not flowering
	HarvestWeight         float64   `json:"harvest_weight"`
	Status                string    `json:"status"`
	StatusDate            time.Time `json:"status_date"`
	CycleTime             int       `json:"cycle_time"`
	StrainUrl             string    `json:"strain_url"`
	EstHarvestDate        time.Time `json:"est_harvest_date"`
	Autoflower            bool      `json:"autoflower"`
	FloweringType         string    `json:"flowering_type"`
	HarvestDate           time.Time `json:"harvest_date"`
}

// SensorData defines the structure for the sensor_data table
type SensorData struct {
	ID         uint      `json:"id" gorm:"primaryKey"`
	SensorID   int       `json:"sensor_id"`
	SensorName string    `json:"sensor_name"`
	Value      float64   `json:"value"`
	CreateDT   time.Time `json:"create_dt"`
}

type SensorDataResponse struct {
	ID         uint      `json:"id"`
	Name       string    `json:"name"`
	Unit       string    `json:"unit"`
	Value      float64   `json:"value"`
	Date       time.Time `json:"date"`
	Inherited  bool      `json:"inherited"` // true if sensor is inherited from the plant's zone rather than directly linked
	IdealLow   *float64  `json:"ideal_low,omitempty"`
	IdealHigh  *float64  `json:"ideal_high,omitempty"`
	RangeState string    `json:"range_state,omitempty"` // "", "ideal", "low", "high"
	IsVPD      bool      `json:"is_vpd,omitempty"`
}

type Settings struct {
	ACI struct {
		Enabled bool `json:"enabled"`
	} `json:"aci"`
	EC struct {
		Enabled bool   `json:"enabled"`
		Server  string `json:"server"`
	} `json:"ec"`
	Cannadb struct {
		Enabled bool   `json:"enabled"`
		BaseURL string `json:"base_url"`
	} `json:"cannadb"`
	PollingInterval    string `json:"polling_interval"`
	GuestMode          bool   `json:"guest_mode"`
	StreamGrabEnabled  bool   `json:"stream_grab_enabled"`
	StreamGrabInterval string `json:"stream_grab_interval"`
	APIKey             string `json:"api_key"`
	// New: allow disabling API ingest from settings form
	DisableAPIIngest    bool   `json:"disable_api_ingest"`
	MCPEnabled          bool   `json:"mcp_enabled"`
	SensorRetentionDays string `json:"sensor_retention_days"`
	LogLevel            string `json:"log_level"`
	MaxBackupSizeMB     string `json:"max_backup_size_mb"`
	Timezone            string `json:"timezone"`
	WeightUnit          string `json:"weight_unit"`
	// Empty leaves the saved day limit as it is.
	WaterAfterDays          string `json:"water_after_days"`
	FeedAfterDays           string `json:"feed_after_days"`
	FeedingCountsAsWatering bool   `json:"feeding_counts_as_watering"`
}

type ACInfinitySettings struct {
	Enabled  bool `json:"enabled"`
	TokenSet bool `json:"token_set"`
}

type EcoWittSettings struct {
	Enabled bool `json:"enabled"`
}

type CannadbSettings struct {
	Enabled bool   `json:"enabled"`
	BaseURL string `json:"base_url"`
}

type SettingsData struct {
	ACI                ACInfinitySettings `json:"aci"`
	EC                 EcoWittSettings    `json:"ec"`
	Cannadb            CannadbSettings    `json:"cannadb"`
	PollingInterval    int                `json:"polling_interval"`
	GuestMode          bool               `json:"guest_mode"`
	StreamGrabEnabled  bool               `json:"stream_grab_enabled"`
	StreamGrabInterval int                `json:"stream_grab_interval"`
	APIKey             string             `json:"api_key"`
	// New: reflect whether API ingest is enabled (true) or disabled (false)
	APIIngestEnabled    bool   `json:"api_ingest_enabled"`
	MCPEnabled          bool   `json:"mcp_enabled"`
	SensorRetentionDays int    `json:"sensor_retention_days"`
	LogLevel            string `json:"log_level"`
	MaxBackupSizeMB     int    `json:"max_backup_size_mb"`
	Timezone            string `json:"timezone"`
	WeightUnit          string `json:"weight_unit"`

	WaterAfterDays          int  `json:"water_after_days"`
	FeedAfterDays           int  `json:"feed_after_days"`
	FeedingCountsAsWatering bool `json:"feeding_counts_as_watering"`
}

type Status struct {
	ID       uint      `json:"id"`
	Status   string    `json:"status"`
	Date     time.Time `json:"date"`
	StatusID int       `json:"status_id"`
	VPDLow   *float64  `json:"vpd_low"`
	VPDHigh  *float64  `json:"vpd_high"`
}

type Strain struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Breeder   string `json:"breeder"`
	BreederID int    `json:"breeder_id"`
	Indica    int    `json:"indica"`
	Sativa    int    `json:"sativa"`
	// FloweringType is photoperiod, fast or auto; Autoflower is true for auto.
	FloweringType string `json:"flowering_type"`
	Autoflower    bool   `json:"autoflower"`
	Feminized     bool   `json:"feminized"`
	Description   string `json:"description"`
	SeedCount     int    `json:"seed_count"`
	CycleTime     int    `json:"cycle_time"`
	// THC and CBD in percent; nil when unknown.
	ThcMin           *float64 `json:"thc_min"`
	ThcMax           *float64 `json:"thc_max"`
	CbdMin           *float64 `json:"cbd_min"`
	CbdMax           *float64 `json:"cbd_max"`
	Url              string   `json:"url"`
	ShortDescription string   `json:"short_desc"`
	Lineage          string   `json:"lineage,omitempty"`
	// CannadbURI is the AT-URI of the source CannaDB record when this strain was
	// imported (empty for manually-created strains). CannadbIndexedAt is that
	// record's indexedAt, kept for future refresh logic.
	CannadbURI       string `json:"cannadb_uri,omitempty"`
	CannadbIndexedAt string `json:"cannadb_indexed_at,omitempty"`
}

// THC is the strain's THC content for display, "" when unknown.
func (s Strain) THC() string { return percentRange(s.ThcMin, s.ThcMax) }

// CBD is the strain's CBD content for display, "" when unknown.
func (s Strain) CBD() string { return percentRange(s.CbdMin, s.CbdMax) }

// percentRange is "18–24%", or "22%" when there is one figure.
func percentRange(low, high *float64) string {
	if low == nil {
		low = high
	}
	if high == nil {
		high = low
	}
	if low == nil {
		return ""
	}
	text := func(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
	if *low == *high {
		return text(*low) + "%"
	}
	return text(*low) + "–" + text(*high) + "%"
}

type StrainLineage struct {
	ID             int             `json:"id"`
	StrainID       int             `json:"strain_id"`
	ParentName     string          `json:"parent_name"`
	ParentStrainID *int            `json:"parent_strain_id"` // nil if parent isn't a full strain entry
	Children       []StrainLineage `json:"children,omitempty"`
}

type Zone struct {
	ID                  uint     `json:"id"`
	Name                string   `json:"name"`
	LeafTempOffset      *float64 `json:"leaf_temp_offset"`
	LeafTempOffsetDark  *float64 `json:"leaf_temp_offset_dark"`
	LightsOn            *string  `json:"lights_on"`
	LightsOff           *string  `json:"lights_off"`
	VPDTempSensorID     *uint    `json:"vpd_temp_sensor_id"`
	VPDHumiditySensorID *uint    `json:"vpd_humidity_sensor_id"`
}

type Stream struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	ZoneID   uint   `json:"zone_id"`
	ZoneName string `json:"zone_name"`
	Visible  bool   `json:"visible"`
}

// SmokeReportCriterion is a user-configurable tasting axis (Aroma, Taste…).
// Criteria are archived via Active rather than deleted when scores already
// reference them: a tasting impression cannot be re-measured the way a plant
// height can, so removal must never destroy recorded history.
type SmokeReportCriterion struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
	Active    bool   `json:"active"`
}

// SmokeReportScore is one criterion's score inside a report. Name is
// denormalised on read so the UI can render an archived criterion's label
// without a second lookup.
type SmokeReportScore struct {
	CriterionID int    `json:"criterion_id"`
	Name        string `json:"name"`
	Value       int    `json:"value"`
}

// SmokeReport is a post-harvest tasting note for one plant. CureDays is
// derived at read time (report_date minus the plant's harvest date) and is
// nil when the plant has no harvest date or when the report predates it.
type SmokeReport struct {
	ID                int                `json:"id"`
	PlantID           int                `json:"plant_id"`
	ReportDate        time.Time          `json:"report_date"`
	ConsumptionMethod string             `json:"consumption_method"`
	Rating            int                `json:"rating"`
	Description       string             `json:"description"`
	CureDays          *int               `json:"cure_days,omitempty"`
	Scores            []SmokeReportScore `json:"scores"`
}

// SmokeReportSummaryRow is one harvest's contribution to a strain average:
// the rating of that plant's most recent report.
type SmokeReportSummaryRow struct {
	PlantID    int       `json:"plant_id"`
	PlantName  string    `json:"plant_name"`
	Rating     int       `json:"rating"`
	ReportDate time.Time `json:"report_date"`
}

// SmokeReportSummary aggregates a strain's tasting notes. Average is the mean
// of Entries' ratings — one entry per harvested plant, using that plant's most
// recent report — so the headline figure always equals the mean of the rows
// displayed beneath it, and a plant tasted ten times does not outweigh a plant
// tasted once. Count is len(Entries): a number of harvests, not of reports.
type SmokeReportSummary struct {
	Average float64                 `json:"average"`
	Count   int                     `json:"count"`
	Entries []SmokeReportSummaryRow `json:"entries"`
}
