package main

import (
	"fmt"
	"net"
	"strings"

	"github.com/google/shlex"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

type viperSettingType struct {
	BirdSocket              string   `mapstructure:"bird_socket"`
	BirdRestrictCmds        bool     `mapstructure:"bird_restrict_cmds"`
	BirdLimitFilters        string   `mapstructure:"bird_limit_filters"`
	BirdLimitPatterns       bool     `mapstructure:"bird_limit_patterns"`
	Listen                  []string `mapstructure:"listen"`
	AllowedNets             string   `mapstructure:"allowed_ips"`
	TracerouteBin           string   `mapstructure:"traceroute_bin"`
	TracerouteFlags         string   `mapstructure:"traceroute_flags"`
	TracerouteRaw           bool     `mapstructure:"traceroute_raw"`
	TracerouteMaxConcurrent int      `mapstructure:"traceroute_max_concurrent"`
	Vrf                     string   `mapstructure:"vrf"`
}

// Parse settings with viper, and convert to legacy setting format
func parseSettings() {
	// Allow both dashes and underscores in flag names
	// e.g., both --traceroute-bin and --traceroute_bin will work
	pflag.CommandLine.SetNormalizeFunc(func(f *pflag.FlagSet, name string) pflag.NormalizedName {
		return pflag.NormalizedName(strings.ReplaceAll(name, "_", "-"))
	})

	viper.AddConfigPath(".")
	viper.AddConfigPath("/etc/bird-lg")
	viper.SetConfigName("bird-lgproxy")
	viper.AllowEmptyEnv(true)
	viper.AutomaticEnv()
	viper.SetEnvPrefix("birdlg")
	viper.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))

	// Legacy environment variables without prefixes
	viper.BindEnv("bird_socket", "BIRD_SOCKET")
	viper.BindEnv("listen", "BIRDLG_LISTEN", "BIRDLG_PROXY_PORT")
	viper.BindEnv("allowed_ips", "ALLOWED_IPS")

	pflag.String("bird", "/var/run/bird/bird.ctl", "socket file for bird, set either in parameter or environment variable BIRD_SOCKET")
	viper.BindPFlag("bird_socket", pflag.Lookup("bird"))

	pflag.StringSlice("listen", []string{"8000"}, "listen address, set either in parameter or environment variable BIRDLG_PROXY_PORT")
	viper.BindPFlag("listen", pflag.Lookup("listen"))

	pflag.String("allowed", "", "IPs or networks allowed to access this proxy, separated by commas. Don't set to allow all IPs.")
	viper.BindPFlag("allowed_ips", pflag.Lookup("allowed"))

	pflag.String("traceroute-bin", "", "traceroute binary file, set either in parameter or environment variable BIRDLG_TRACEROUTE_BIN")
	viper.BindPFlag("traceroute_bin", pflag.Lookup("traceroute-bin"))

	pflag.String("traceroute-flags", "", "traceroute flags, supports multiple flags separated with space.")
	viper.BindPFlag("traceroute_flags", pflag.Lookup("traceroute-flags"))

	pflag.Bool("traceroute-raw", false, "whether to display traceroute outputs raw; set via parameter or environment variable BIRDLG_TRACEROUTE_RAW")
	viper.BindPFlag("traceroute_raw", pflag.Lookup("traceroute-raw"))

	pflag.Int("traceroute-max-concurrent", 10, "max concurrent traceroute requests allowed")
	viper.BindPFlag("traceroute_max_concurrent", pflag.Lookup("traceroute-max-concurrent"))

	pflag.Bool("bird-restrict-cmds", true, "restrict bird commands to 'show protocols' and 'show route' only")
	viper.BindPFlag("bird_restrict_cmds", pflag.Lookup("bird-restrict-cmds"))

	pflag.String("bird-limit-filters", "limited", "filter/where policy for show route: disabled, limited, or enabled")
	viper.BindPFlag("bird_limit_filters", pflag.Lookup("bird-limit-filters"))

	pflag.Bool("bird-limit-patterns", true, "reject quoted wildcard patterns in 'show protocols' (patmatch)")
	viper.BindPFlag("bird_limit_patterns", pflag.Lookup("bird-limit-patterns"))

	pflag.String("vrf", "", "VRF device to bind TCP sockets to (Linux only)")
	viper.BindPFlag("vrf", pflag.Lookup("vrf"))

	pflag.Parse()

	if err := viper.ReadInConfig(); err != nil {
		println("Warning on reading config: " + err.Error())
	}

	viperSettings := viperSettingType{}
	if err := viper.Unmarshal(&viperSettings); err != nil {
		panic(err)
	}

	setting.birdSocket = viperSettings.BirdSocket
	setting.birdRestrictCmds = viperSettings.BirdRestrictCmds
	setting.birdLimitFilters = mustParseBirdFilterMode(viperSettings.BirdLimitFilters)
	setting.birdLimitPatterns = viperSettings.BirdLimitPatterns
	setting.listen = viperSettings.Listen

	if viperSettings.AllowedNets != "" {
		for _, arg := range strings.Split(viperSettings.AllowedNets, ",") {

			// if argument is an IP address, convert to CIDR by adding a suitable mask
			if !strings.Contains(arg, "/") {
				if strings.Contains(arg, ":") {
					// IPv6 address with /128 mask
					arg += "/128"
				} else {
					// IPv4 address with /32 mask
					arg += "/32"
				}
			}

			// parse the network
			_, netip, err := net.ParseCIDR(arg)
			if err != nil {
				fmt.Printf("Failed to parse CIDR %s: %s\n", arg, err.Error())
				continue
			}
			setting.allowedNets = append(setting.allowedNets, netip)

		}
	} else {
		setting.allowedNets = []*net.IPNet{}
	}

	var err error
	setting.tr_bin = viperSettings.TracerouteBin
	setting.tr_flags, err = shlex.Split(viperSettings.TracerouteFlags)
	if err != nil {
		panic(err)
	}

	setting.tr_raw = viperSettings.TracerouteRaw
	setting.tr_max_concurrent = viperSettings.TracerouteMaxConcurrent
	setting.vrf = viperSettings.Vrf

	fmt.Printf("%#v\n", setting)
}
