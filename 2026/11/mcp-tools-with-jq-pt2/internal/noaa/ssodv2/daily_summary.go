package ssodv2

import (
	"fmt"
	"strconv"
	"strings"

	"kellegous/jqmcp/internal/noaa/ghcnd"
	"kellegous/jqmcp/internal/noaa/internal"
)

// missingValue is the numeric sentinel NOAA writes for measurements it did not
// report. It is converted to nil and is never stored in a DailySummary.
const missingValue = -9999.9

// PrecipitationFlag records how the daily total was derived. A numeric
// code records the number of hourly precipitation reports summed.
type PrecipitationFlag string

const (
	PrecipitationFlagBlank             PrecipitationFlag = ""
	PrecipitationFlagOne6HourReport    PrecipitationFlag = "A"
	PrecipitationFlagTwo6HourReports   PrecipitationFlag = "B"
	PrecipitationFlagThree6HourReports PrecipitationFlag = "C"
	PrecipitationFlagFour6HourReports  PrecipitationFlag = "D"
	PrecipitationFlagOne12HourReport   PrecipitationFlag = "E"
	PrecipitationFlagTwo12HourReports  PrecipitationFlag = "F"
	PrecipitationFlagOne24HourReport   PrecipitationFlag = "G"
	PrecipitationFlagObservedWithZero  PrecipitationFlag = "H" // Reported as 0, or not calculable; precipitation occurred, possibly a trace.
	PrecipitationFlagNoReport          PrecipitationFlag = "I" // Neither an amount nor an occurrence reported.
)

// IsValid reports whether the flag is blank or a recognized SSOD code.
func (f PrecipitationFlag) IsValid() bool {
	switch f {
	case PrecipitationFlagBlank,
		PrecipitationFlagOne6HourReport, PrecipitationFlagTwo6HourReports,
		PrecipitationFlagThree6HourReports, PrecipitationFlagFour6HourReports,
		PrecipitationFlagOne12HourReport, PrecipitationFlagTwo12HourReports,
		PrecipitationFlagOne24HourReport, PrecipitationFlagObservedWithZero,
		PrecipitationFlagNoReport:
		return true
	default:
		n, err := strconv.Atoi(string(f))
		return err == nil && n >= 1 && n <= 24 && string(f) == strconv.Itoa(n)
	}
}

// DailySummary holds SSOD v2 measurements in NOAA's published units.
// A measurement that NOAA did not report is nil.
type DailySummary struct {
	StationID ghcnd.StationID `json:"station_id" jsonschema:"GHCNd station ID"`
	Day       Day             `json:"day" jsonschema:"Calendar day (UTC) that this summary covers, in YYYY-MM-DD format"`

	Temperature                      *float64          `json:"temperature,omitempty" jsonschema:"Mean temperature in degrees Celsius. Null if NOAA did not report it."`
	TemperatureObservationCount      int               `json:"temperature_observation_count" jsonschema:"Number of observations used to compute the mean temperature"`
	DewPoint                         *float64          `json:"dew_point,omitempty" jsonschema:"Mean dew point temperature in degrees Celsius. Null if NOAA did not report it."`
	DewPointObservationCount         int               `json:"dew_point_observation_count" jsonschema:"Number of observations used to compute the mean dew point"`
	SeaLevelPressure                 *float64          `json:"sea_level_pressure,omitempty" jsonschema:"Mean sea level pressure in hectopascals. Null if NOAA did not report it."`
	SeaLevelPressureObservationCount int               `json:"sea_level_pressure_observation_count" jsonschema:"Number of observations used to compute the mean sea level pressure"`
	StationPressure                  *float64          `json:"station_pressure,omitempty" jsonschema:"Mean station-level pressure in hectopascals. Null if NOAA did not report it."`
	StationPressureObservationCount  int               `json:"station_pressure_observation_count" jsonschema:"Number of observations used to compute the mean station-level pressure"`
	Visibility                       *float64          `json:"visibility,omitempty" jsonschema:"Mean visibility in kilometers. Null if NOAA did not report it."`
	VisibilityObservationCount       int               `json:"visibility_observation_count" jsonschema:"Number of observations used to compute the mean visibility"`
	WindSpeed                        *float64          `json:"wind_speed,omitempty" jsonschema:"Mean wind speed in meters per second. Null if NOAA did not report it."`
	WindSpeedObservationCount        int               `json:"wind_speed_observation_count" jsonschema:"Number of observations used to compute the mean wind speed"`
	MaxSustainedWindSpeed            *float64          `json:"max_sustained_wind_speed,omitempty" jsonschema:"Maximum sustained wind speed in meters per second. Null if NOAA did not report it."`
	MaxGustWindSpeed                 *float64          `json:"max_gust_wind_speed,omitempty" jsonschema:"Maximum wind gust speed in meters per second. Null if NOAA did not report it."`
	MaxTemperature                   *float64          `json:"max_temperature,omitempty" jsonschema:"Maximum temperature in degrees Celsius. Null if NOAA did not report it."`
	MaxTemperatureWasDerived         bool              `json:"max_temperature_was_derived" jsonschema:"True if the maximum temperature was derived from hourly reports rather than the SYNOP/FM12 climate code group"`
	MinTemperature                   *float64          `json:"min_temperature,omitempty" jsonschema:"Minimum temperature in degrees Celsius. Null if NOAA did not report it."`
	MinTemperatureWasDerived         bool              `json:"min_temperature_was_derived" jsonschema:"True if the minimum temperature was derived from hourly reports rather than the SYNOP/FM12 climate code group"`
	Precipitation                    *float64          `json:"precipitation,omitempty" jsonschema:"Total precipitation in millimeters. Null if NOAA did not report it."`
	PrecipitationFlags               PrecipitationFlag `json:"precipitation_flags,omitempty" jsonschema:"How the precipitation total was derived. Blank, a letter A-I (A-D: one to four 6-hour reports; E-F: one or two 12-hour reports; G: one 24-hour report; H: reported as 0, or the amount could not be calculated but precipitation occurred, possibly a trace; I: no amount or occurrence reported), or a number 1-24 giving the count of hourly reports summed."`
	SnowDepth                        *float64          `json:"snow_depth,omitempty" jsonschema:"Snow depth in millimeters. Null if NOAA did not report it."`

	Fog            bool `json:"fog" jsonschema:"True if fog was observed"`
	RainDrizzle    bool `json:"rain_drizzle" jsonschema:"True if rain was observed"`
	SnowIcePellets bool `json:"snow_ice_pellets" jsonschema:"True if snow or ice pellets were observed"`
	Hail           bool `json:"hail" jsonschema:"True if hail was observed"`
	Thunder        bool `json:"thunder" jsonschema:"True if thunder was observed"`
	Tornado        bool `json:"tornado" jsonschema:"True if a tornado or funnel cloud was observed"`
}

var dailyColumns = []string{
	"STATION", "DATE",
	"mean_temperature", "mean_temperature_Measurement_Code",
	"mean_dew_point_temperature", "mean_dew_point_temperature_Measurement_Code",
	"mean_sea_level_pressure", "mean_sea_level_pressure_Measurement_Code",
	"mean_station_level_pressure", "mean_station_level_pressure_Measurement_Code",
	"mean_visibility", "mean_visibility_Measurement_Code",
	"mean_wind_speed", "mean_wind_speed_Measurement_Code",
	"max_wind_speed", "max_wind_gust",
	"max_temperature", "max_temperature_Measurement_Code",
	"min_temperature", "min_temperature_Measurement_Code",
	"total_precipitation", "total_precipitation_Measurement_Code", "snow_depth", "observed_pres_wx",
}

func dailySummaryFromRecord(row internal.CSVRow) (*DailySummary, error) {
	id, err := ghcnd.ParseStationID(row.Get("STATION"))
	if err != nil {
		return nil, err
	}
	day, err := ParseDay(row.Get("DATE"))
	if err != nil {
		return nil, fmt.Errorf("parse daily summary DATE: %w", err)
	}
	precipitationFlag := PrecipitationFlag(row.Get("total_precipitation_Measurement_Code"))
	if !precipitationFlag.IsValid() {
		return nil, fmt.Errorf("invalid total_precipitation_Measurement_Code %q", precipitationFlag)
	}
	summary := DailySummary{
		StationID:                id,
		Day:                      day,
		PrecipitationFlags:       precipitationFlag,
		MaxTemperatureWasDerived: row.Get("max_temperature_Measurement_Code") == "*",
		MinTemperatureWasDerived: row.Get("min_temperature_Measurement_Code") == "*",
	}

	for _, field := range []struct {
		column string
		dest   **float64
	}{
		{"mean_temperature", &summary.Temperature},
		{"mean_dew_point_temperature", &summary.DewPoint},
		{"mean_sea_level_pressure", &summary.SeaLevelPressure},
		{"mean_station_level_pressure", &summary.StationPressure},
		{"mean_visibility", &summary.Visibility},
		{"mean_wind_speed", &summary.WindSpeed},
		{"max_wind_speed", &summary.MaxSustainedWindSpeed},
		{"max_wind_gust", &summary.MaxGustWindSpeed},
		{"max_temperature", &summary.MaxTemperature},
		{"min_temperature", &summary.MinTemperature},
		{"total_precipitation", &summary.Precipitation},
		{"snow_depth", &summary.SnowDepth},
	} {
		if row.Get(field.column) == "" {
			continue
		}
		n, err := row.GetNumber(field.column)
		if err != nil {
			return nil, err
		}
		if n == missingValue {
			continue
		}
		*field.dest = &n
	}

	for _, field := range []struct {
		column string
		dest   *int
	}{
		{"mean_temperature_Measurement_Code", &summary.TemperatureObservationCount},
		{"mean_dew_point_temperature_Measurement_Code", &summary.DewPointObservationCount},
		{"mean_sea_level_pressure_Measurement_Code", &summary.SeaLevelPressureObservationCount},
		{"mean_station_level_pressure_Measurement_Code", &summary.StationPressureObservationCount},
		{"mean_visibility_Measurement_Code", &summary.VisibilityObservationCount},
		{"mean_wind_speed_Measurement_Code", &summary.WindSpeedObservationCount},
	} {
		value := row.Get(field.column)
		if value == "" {
			continue
		}
		n, err := strconv.Atoi(value)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", field.column, err)
		}
		if n < 0 {
			return nil, fmt.Errorf("%s must be nonnegative, got %d", field.column, n)
		}
		*field.dest = n
	}

	weather := row.Get("observed_pres_wx")
	if len(weather) != 6 || strings.Trim(weather, "01") != "" {
		return nil, fmt.Errorf("observed_pres_wx must be six binary digits, got %q", weather)
	}
	summary.Fog = weather[0] == '1'
	summary.RainDrizzle = weather[1] == '1'
	summary.SnowIcePellets = weather[2] == '1'
	summary.Hail = weather[3] == '1'
	summary.Thunder = weather[4] == '1'
	summary.Tornado = weather[5] == '1'
	return &summary, nil
}
