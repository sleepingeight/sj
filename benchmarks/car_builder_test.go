package benchmarks

import (
	"math/rand"
	"testing"

	"github.com/sleepingeight/sj/builder"
)

// Port of benchmark/car_builder/benchmark_car_builder.cpp.

type workloadBenchCar struct {
	make         string
	model        string
	year         int64
	tirePressure [4]float64
}

func workloadBenchGenerateCars(count int) []workloadBenchCar {
	makes := []string{"Toyota", "Honda", "Ford", "BMW", "Mazda"}
	models := []string{"Camry", "Civic", "Focus", "320i", "3"}
	rng := rand.New(rand.NewSource(20240603))
	cars := make([]workloadBenchCar, count)
	for i := range cars {
		car := &cars[i]
		car.make = makes[rng.Intn(len(makes))]
		car.model = models[rng.Intn(len(models))]
		car.year = int64(2000 + rng.Intn(26))
		for j := range car.tirePressure {
			car.tirePressure[j] = 30.0 + rng.Float64()*15.0
		}
	}
	return cars
}

func workloadBenchSerializeCars(sb *builder.Builder, cars []workloadBenchCar) ([]byte, error) {
	sb.Reset()
	sb.StartArray()
	for i := range cars {
		car := &cars[i]
		sb.StartObject()
		sb.Key("make").AppendString(car.make)
		sb.Key("model").AppendString(car.model)
		sb.Key("year").AppendInt64(car.year)
		sb.Key("tire_pressure").StartArray()
		for _, pressure := range car.tirePressure {
			sb.AppendFloat64(pressure)
		}
		sb.EndArray()
		sb.EndObject()
	}
	sb.EndArray()
	return sb.Bytes()
}

func BenchmarkStringBuilder(b *testing.B) {
	cars := workloadBenchGenerateCars(100000)
	var sb builder.Builder
	volumeBytes, err := workloadBenchSerializeCars(&sb, cars)
	if err != nil {
		b.Fatal(err)
	}
	volume := len(volumeBytes)
	b.SetBytes(int64(volume))
	b.ReportAllocs()
	for b.Loop() {
		out, err := workloadBenchSerializeCars(&sb, cars)
		if err != nil {
			b.Fatal(err)
		}
		workloadBenchSinkBytes = out
	}
}
