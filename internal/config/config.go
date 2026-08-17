package config

import "github.com/spf13/viper"

type Config struct {
	HTTPAddr, DatabaseURL, PackageRoot string
	SegmentSize                        int
}

func Load() Config {
	viper.SetDefault("HTTP_ADDR", ":8080")
	viper.SetDefault("PACKAGE_ROOT", "./runtime/packages")
	viper.SetDefault("SEGMENT_SIZE", 100)
	viper.AutomaticEnv()
	return Config{HTTPAddr: viper.GetString("HTTP_ADDR"), DatabaseURL: viper.GetString("DATABASE_URL"), PackageRoot: viper.GetString("PACKAGE_ROOT"), SegmentSize: viper.GetInt("SEGMENT_SIZE")}
}
