package ssodv2

import (
	"encoding/csv"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"kellegous/jqmcp/internal/noaa/internal"
)

const dailySummaryHeader = "STATION,Station_name,DATE,Year,Month,Day,LATITUDE,LONGITUDE,ELEVATION,mean_temperature,mean_temperature_Measurement_Code,mean_dew_point_temperature,mean_dew_point_temperature_Measurement_Code,mean_sea_level_pressure,mean_sea_level_pressure_Measurement_Code,mean_station_level_pressure,mean_station_level_pressure_Measurement_Code,mean_visibility,mean_visibility_Measurement_Code,mean_wind_speed,mean_wind_speed_Measurement_Code,max_wind_speed,max_wind_gust,max_temperature,max_temperature_Measurement_Code,min_temperature,min_temperature_Measurement_Code,total_precipitation,total_precipitation_Measurement_Code,snow_depth,observed_pres_wx"

// Asheville AP, from NOAA's SSOD 2023 station file.
const dailySummaryCSV = "USW00003812,ASHEVILLE AP,2023-01-01,2023,1,1,35.4317,-82.5378,645.6,9.8,24,7.4,24,1017.8,24,940.8,20,6.8,24,1.2,24,3.1,-9999.9,17.8,*,5.0,*,0.0,24,-9999.9,100000"

func TestDailySummaryFromRecord(t *testing.T) {
	records := internal.ReadCSV(strings.NewReader(dailySummaryHeader+"\n"+dailySummaryCSV), dailyColumns, dailySummaryFromRecord)
	observations := collectClientRecords(t, records)
	if len(observations) != 1 {
		t.Fatalf("got %d observations, want 1", len(observations))
	}
	want := DailySummary{
		StationID: "USW00003812", Day: NewDay(2023, time.January, 1),
		Temperature: floatPtr(9.8), TemperatureObservationCount: 24,
		DewPoint: floatPtr(7.4), DewPointObservationCount: 24,
		SeaLevelPressure: floatPtr(1017.8), SeaLevelPressureObservationCount: 24,
		StationPressure: floatPtr(940.8), StationPressureObservationCount: 20,
		Visibility: floatPtr(6.8), VisibilityObservationCount: 24,
		WindSpeed: floatPtr(1.2), WindSpeedObservationCount: 24,
		MaxSustainedWindSpeed: floatPtr(3.1), MaxGustWindSpeed: nil,
		MaxTemperature: floatPtr(17.8), MaxTemperatureWasDerived: true,
		MinTemperature: floatPtr(5), MinTemperatureWasDerived: true,
		Precipitation: floatPtr(0), PrecipitationFlags: "24", SnowDepth: nil, Fog: true,
	}
	if got := *observations[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// TestDailySummaryFromRecordMissing checks that both an empty cell and the
// literal NOAA sentinel become nil, and that a real zero is kept.
func TestDailySummaryFromRecordMissing(t *testing.T) {
	fields := strings.Split(dailySummaryCSV, ",")
	columns := strings.Split(dailySummaryHeader, ",")
	fields[slices.Index(columns, "mean_visibility")] = ""
	fields[slices.Index(columns, "mean_wind_speed")] = "-9999.9"
	fields[slices.Index(columns, "total_precipitation")] = "0.0"
	input := dailySummaryHeader + "\n" + strings.Join(fields, ",")
	observations := collectClientRecords(t, internal.ReadCSV(strings.NewReader(input), dailyColumns, dailySummaryFromRecord))
	got := observations[0]
	if got.Visibility != nil {
		t.Errorf("Visibility = %v, want nil for an empty cell", *got.Visibility)
	}
	if got.WindSpeed != nil {
		t.Errorf("WindSpeed = %v, want nil for the sentinel", *got.WindSpeed)
	}
	if got.Precipitation == nil || *got.Precipitation != 0 {
		t.Errorf("Precipitation = %v, want a real zero", got.Precipitation)
	}
}

func floatPtr(f float64) *float64 {
	return &f
}

func TestDailySummaryFromRecordInvalid(t *testing.T) {
	columns := strings.Split(dailySummaryHeader, ",")
	for _, tt := range []struct{ column, value string }{
		{"DATE", "2023-02-30"},
		{"mean_temperature", "NaN"},
		{"mean_temperature_Measurement_Code", "1.5"},
		{"total_precipitation", "invalid"},
		{"total_precipitation_Measurement_Code", "J"},
		{"total_precipitation_Measurement_Code", "25"},
		{"observed_pres_wx", "1000"},
		{"observed_pres_wx", "10000X"},
	} {
		t.Run(tt.column+"/"+tt.value, func(t *testing.T) {
			fields := strings.Split(dailySummaryCSV, ",")
			fields[slices.Index(columns, tt.column)] = tt.value
			input := dailySummaryHeader + "\n" + strings.Join(fields, ",")
			for _, err := range internal.ReadCSV(strings.NewReader(input), dailyColumns, dailySummaryFromRecord) {
				if err == nil || !strings.Contains(err.Error(), tt.column) {
					t.Fatalf("got %v, want an error for %s", err, tt.column)
				}
			}
		})
	}

	short := dailySummaryCSV[:strings.LastIndexByte(dailySummaryCSV, ',')]
	checkClientReadError(t, internal.ReadCSV(strings.NewReader(dailySummaryHeader+"\n"+short), dailyColumns, dailySummaryFromRecord), csv.ErrFieldCount)
}
