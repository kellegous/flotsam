package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/fullstorydev/go/errgroup"
	"github.com/kellegous/glue/fn"
	"github.com/kellegous/poop"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

type Config struct {
	ToolStrategies []string `yaml:"tool_strategies"`
	Baseline       string   `yaml:"baseline"`
	Models         []Model  `yaml:"models"`
}

type Flags struct {
	CfgFile          string
	DataDir          string
	Overwrite        bool
	ConcurrencyLimit int
}

func (f *Flags) Register(fs *pflag.FlagSet) {
	fs.StringVar(
		&f.CfgFile,
		"config",
		"runevals.yaml",
		"Path to the configuration file")
	fs.StringVar(
		&f.DataDir,
		"data-dir",
		"data",
		"Path to the data directory")
	fs.BoolVar(
		&f.Overwrite,
		"overwrite",
		false,
		"Overwrite existing data files")
	fs.IntVar(
		&f.ConcurrencyLimit,
		"concurrency-limit",
		4,
		"Concurrency limit")
}

func ReadConfig(cfgFile string) (_ *Config, err error) {
	r, err := os.Open(cfgFile)
	if err != nil {
		return nil, err
	}
	defer fn.WithCare(r.Close, &err)

	var cfg Config
	if err := yaml.NewDecoder(r).Decode(&cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

type Model struct {
	Provider string       `yaml:"provider"`
	Name     string       `yaml:"name"`
	Config   ConfigValues `yaml:"config"`
}

type ConfigValues map[string]string

func (c *ConfigValues) UnmarshalYAML(unmarshal func(any) error) error {
	m := make(map[string]string)
	if err := unmarshal(&m); err != nil {
		return err
	}

	for k, v := range m {
		resolved, err := resolveValue(v)
		if err != nil {
			return err
		}
		m[k] = resolved
	}

	*c = ConfigValues(m)

	return nil
}

func (m *Model) AsFlag() string {
	var vals []string
	for k, v := range m.Config {
		vals = append(vals, fmt.Sprintf("%s=%s", k, v))
	}
	return fmt.Sprintf("%s:%s", m.Provider, strings.Join(vals, ","))
}

func newRootCmd() *cobra.Command {
	var flags Flags
	cmd := &cobra.Command{
		Use:   "runevals",
		Short: "Run evaluations",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			if err := run(cmd.Context(), &flags, args[0]); err != nil {
				poop.HitFan(err)
			}
		},
	}

	flags.Register(cmd.Flags())

	return cmd
}

func runPrompts(
	ctx context.Context,
	binPath string,
	flags *Flags,
	model Model,
	toolStrategy string,
	src string,
) (_ string, err error) {
	dst := filepath.Join(
		flags.DataDir,
		fmt.Sprintf("%s-%s.json", model.Name, toolStrategy))

	// if the file already exists and overwrite is not set, skip
	if _, err := os.Stat(dst); err == nil && !flags.Overwrite {
		return dst, nil
	}

	r, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer fn.WithCare(r.Close, &err)

	w, err := os.Create(dst)
	if err != nil {
		return "", poop.Chain(err)
	}
	defer fn.WithCare(w.Close, &err)

	cmd := exec.CommandContext(
		ctx,
		binPath,
		"run-prompts",
		"--model", model.AsFlag(),
		"--tool-strategy", toolStrategy,
	)
	cmd.Stdout = w
	cmd.Stdin = r
	cmd.Stderr = os.Stderr

	return dst, poop.Chain(cmd.Run())
}
func run(ctx context.Context, flags *Flags, src string) error {
	if flags.ConcurrencyLimit <= 0 {
		return fmt.Errorf("concurrency limit must be greater than 0")
	}

	cfg, err := ReadConfig(flags.CfgFile)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(flags.DataDir, 0755); err != nil {
		return err
	}

	binPath := filepath.Join(filepath.Dir(os.Args[0]), "agentctl")

	g := errgroup.WithLimit(flags.ConcurrencyLimit).New(ctx)

	for _, model := range cfg.Models {
		for _, ts := range cfg.ToolStrategies {
			g.Go(func(ctx context.Context) error {
				dst, err := runPrompts(
					ctx,
					binPath,
					flags,
					model,
					ts,
					src,
				)
				if err != nil {
					return poop.Chain(err)
				}

				fmt.Printf("%-18s %-10s %s\n", model.Name, ts, dst)
				return nil
			})
		}
	}

	return poop.Chain(g.Wait())
}

func resolveValue(expr string) (string, error) {
	// $(...) shell expansion
	if strings.HasPrefix(expr, "$(") && strings.HasSuffix(expr, ")") {
		sh := strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(expr, ")"), "$("))
		if sh == "" {
			return "", poop.New("empty $(...) command")
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		cmd := exec.CommandContext(ctx, "sh", "-c", sh)
		out, err := cmd.Output()
		if err != nil {
			return "", poop.Newf("$(...) command failed: %v", err)
		}

		return strings.TrimSpace(string(out)), nil
	}

	// ${ENV} environment variable expansion
	if strings.HasPrefix(expr, "${") && strings.HasSuffix(expr, "}") {
		env := strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(expr, "}"), "${"))
		if env == "" {
			return "", poop.New("empty ${ENV} expression")
		}

		return os.Getenv(env), nil
	}

	if expr != "" {
		return expr, nil
	}

	return "", poop.New("empty API key expression")
}
