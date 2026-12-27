package cli

import (
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"slices"

	"github.com/thushan/smash/internal/algorithms"
	"github.com/thushan/smash/internal/smash"
	"github.com/thushan/smash/internal/theme"
	"github.com/thushan/smash/pkg/indexer"
	"github.com/thushan/smash/pkg/slicer"

	"github.com/spf13/cobra"
	"github.com/thediveo/enumflag/v2"
)

var (
	af      *smash.Flags
	rootCmd = &cobra.Command{
		Use:          "smash [flags] [locations-to-smash]",
		Short:        "Find duplicates fast!",
		Long:         "",
		SilenceUsage: true,
		RunE:         runE,
	}
)

func init() {
	af = &smash.Flags{}
	rootCmd.SilenceErrors = true
	rootCmd.PersistentFlags().Var(
		enumflag.New(&af.Algorithm, "algorithm", algorithms.HashAlgorithms, enumflag.EnumCaseInsensitive),
		"algorithm",
		"Algorithm to use to hash files. Supported: xxhash, murmur3, md5, sha512, sha256 (full list, see readme)")
	flags := rootCmd.Flags()
	flags.StringSliceVarP(&af.Base, "base", "", nil, "Additional directories to scan alongside the input directories")
	flags.StringSliceVarP(&af.ExcludeFile, "exclude-file", "", nil, "Comma-separated file globs, e.g. --exclude-file='.gitignore,*.csv'")
	flags.StringSliceVarP(&af.ExcludeDir, "exclude-dir", "", nil, "Comma-separated directory globs, e.g. --exclude-dir=.git,.idea")
	flags.IntVarP(&af.MaxThreads, "max-threads", "p", runtime.NumCPU(), "Maximum threads to utilise")
	flags.IntVarP(&af.MaxWorkers, "max-workers", "w", runtime.NumCPU(), "Maximum workers to utilise when smashing")
	flags.Int64VarP(&af.MinSize, "min-size", "G", 0, "Minimum file size to consider for hashing (in bytes)")
	flags.Int64VarP(&af.MaxSize, "max-size", "L", 0, "Maximum file size to consider for hashing (in bytes)")
	flags.IntVarP(&af.ProgressUpdate, "progress-update", "", 5, "Update progress every x seconds")
	flags.IntVarP(&af.ShowTop, "show-top", "", 10, "Show the top x duplicates")
	flags.BoolVarP(&af.HideTopList, "no-top-list", "", false, "Hides top x duplicates list")
	flags.BoolVarP(&af.ShowDuplicates, "show-duplicates", "", false, "Show full list of duplicates")
	flags.BoolVarP(&af.DisableSlicing, "disable-slicing", "", false, "Disable slicing & hash the full file instead")
	flags.BoolVarP(&af.DisableMeta, "disable-meta", "", false, "Disable storing of meta-data to improve hashing mismatches")
	flags.BoolVarP(&af.DisableAutoText, "disable-autotext", "", false, "Skip text detection and allow slicing large text files")
	flags.BoolVarP(&af.IgnoreEmpty, "ignore-empty", "", true, "Ignore empty/zero byte files")
	flags.BoolVarP(&af.IgnoreHidden, "ignore-hidden", "", true, "Ignore hidden files & folders Eg. files/folders starting with '.'")
	flags.BoolVarP(&af.IgnoreSystem, "ignore-system", "", true, "Ignore system files & folders Eg. '$MFT', '.Trash'")
	flags.BoolVarP(&af.Silent, "silent", "q", false, "Run in silent mode")
	flags.BoolVarP(&af.Recurse, "recurse", "r", false, "Recursively search directories for files")
	flags.BoolVarP(&af.Verbose, "verbose", "", false, "Run in verbose mode")
	flags.BoolVarP(&af.Profile, "profile", "", false, "Enable Go Profiler - see localhost:1984/debug/pprof")
	flags.BoolVarP(&af.HideProgress, "no-progress", "", false, "Disable progress updates")
	flags.BoolVarP(&af.HideOutput, "no-output", "", false, "Disable report output")
	flags.BoolVarP(&af.ShowNerdStats, "nerd-stats", "", false, "Show nerd stats")
	flags.BoolVarP(&af.ShowVersion, "version", "v", false, "Show version information")
	flags.StringVarP(&af.OutputFile, "output-file", "o", "", "Export analysis as JSON (generated automatically like ./report-*.json)")
	flags.IntVarP(&af.Slices, "slices", "", slicer.DefaultSlices, "Number of middle slices, in addition to the head and tail")
	flags.Int64VarP(&af.SliceSize, "slice-size", "", slicer.DefaultSliceSize, "Size of a Slice (in bytes)")
	flags.Int64VarP(&af.SliceThreshold, "slice-threshold", "", slicer.DefaultThreshold, "Threshold to use for slicing (in bytes) - if file is smaller than this, it won't be sliced")
}

func Main() {
	log.SetFlags(log.Flags() &^ (log.Ldate | log.Ltime))
	log.SetOutput(os.Stdout)
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "smash:", err)
		os.Exit(1)
	}
}

func runE(command *cobra.Command, args []string) error {

	if len(args) == 0 {
		wd, err := os.Getwd()
		if err != nil {
			wd = "."
		}
		args = []string{wd}
	}

	locations := verifyLocations(append(args, af.Base...), af.Silent)
	if len(locations) == 0 {
		return errors.New("no valid locations to smash :(")
	}

	a := smash.App{
		Flags:     af,
		Args:      args,
		Locations: locations,
	}
	return a.Run()
}

func verifyLocations(locations []string, silent bool) []indexer.LocationFS {
	var vl []indexer.LocationFS
	var roots []os.FileInfo
	for _, location := range locations {
		info, err := os.Stat(location)
		if err != nil || !info.IsDir() {
			if !silent {
				theme.Warn.Println("Ignoring invalid directory ", theme.ColourFilename(location))
			}
			continue
		}
		if slices.ContainsFunc(roots, func(root os.FileInfo) bool { return os.SameFile(root, info) }) {
			continue
		}
		roots = append(roots, info)
		l := indexer.NewLocationFS(indexer.Local, location, os.DirFS(location))
		vl = append(vl, *l)
	}
	return vl
}
