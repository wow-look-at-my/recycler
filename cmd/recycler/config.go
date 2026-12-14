package main

import (
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/spf13/cobra"
	"github.com/wow-look-at-my/recycler"
	"github.com/wow-look-at-my/recycler/internal/daemon"
	"github.com/wow-look-at-my/recycler/internal/pressure"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Show or change how much free space the daemon keeps",
	Long: `Show the daemon settings, and what they mean on each filesystem holding a bin.

  min-free   free space the daemon keeps on each filesystem holding a bin,
             as 20GB, 5GiB or 15%. The built-in floor is a fortieth of
             the filesystem, at most 200 GiB, and no setting goes under it: below
             it a recycle deletes instead. No setting goes over half of the
             filesystem either, or the daemon would chase it by giving back
             every recycled item.
  verbose    true makes the daemon log each sweep and why each item went.
  folders    directories the daemon keeps under a size: see "recycler config
             folder add". No folder is capped until you add one.
  discard    patterns of paths nothing is kept from, such as build folders: a
             recycle from one deletes permanently. See "recycler config
             discard". No path is discarded until you add a pattern.

A running daemon reads a change on its next tick. An AI agent session (one with
CLAUDECODE, GROK_BUILD or a like variable set) may read the settings but not
change them.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := recycler.LoadDaemonSettings()
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		minFree := s.MinFree
		if minFree == "" {
			minFree = "built-in (a fortieth of each filesystem, at most 200 GiB)"
		}
		fmt.Fprintf(out, "min-free: %s\n", minFree)
		fmt.Fprintf(out, "verbose: %t\n", s.Verbose)
		if len(s.Folders) == 0 {
			fmt.Fprintln(out, "folders: none")
		}
		for _, f := range s.Folders {
			fmt.Fprintf(out, "folder: %s\n", f)
		}
		if len(s.Discard) == 0 {
			fmt.Fprintln(out, "discard: none")
		}
		for _, pattern := range s.Discard {
			fmt.Fprintf(out, "discard: %s\n", pattern)
		}
		if path, err := recycler.DaemonSettingsPath(); err == nil {
			fmt.Fprintf(out, "file: %s\n", path)
		}
		targets, err := recycler.DaemonTargets(s)
		if err != nil {
			return err
		}
		for _, t := range targets {
			fmt.Fprintf(out, "%s: %s free of %s; sweeps under %s free, up to %s\n", t.Dir,
				pressure.Bytes(t.Avail), pressure.Bytes(t.Total), pressure.Bytes(t.Trigger), pressure.Bytes(t.Recover))
		}
		return nil
	},
}

var configSetCmd = &cobra.Command{
	Use:   "set <min-free|verbose> <value>",
	Short: "Change a daemon setting",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return changeSetting(cmd, args[0], args[1], true)
	},
}

var configUnsetCmd = &cobra.Command{
	Use:   "unset <min-free|verbose>",
	Short: "Put a daemon setting back to its built-in value",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return changeSetting(cmd, args[0], "", false)
	},
}

func changeSetting(cmd *cobra.Command, key, value string, set bool) error {
	s, err := recycler.LoadDaemonSettings()
	if err != nil {
		return err
	}
	switch key {
	case "min-free":
		if set {
			if _, err := recycler.ParseAmount(value); err != nil {
				return err
			}
		}
		s.MinFree = value
	case "verbose":
		s.Verbose = false
		if set {
			if s.Verbose, err = strconv.ParseBool(value); err != nil {
				return fmt.Errorf("verbose takes true or false, not %q", value)
			}
		}
	default:
		return fmt.Errorf("unknown setting %q: the settings are min-free and verbose", key)
	}
	if err := recycler.SaveDaemonSettings(s); err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), "saved; a running daemon reads it on its next tick")
	return nil
}

var configFolderCmd = &cobra.Command{
	Use:   "folder",
	Short: "Keep a directory under a size",
	Long: `Have the daemon keep a directory under a size, giving back its least
recently used files first.

  recycler config folder add /tmp 10GB --delete
  recycler config folder add ~/Downloads/cache 20GB
  recycler config folder remove /tmp

Files go to the recycle bin unless the folder was added with --delete, which
removes them permanently. Every regular file in the directory counts toward
the size. Only your own files go, and only those not used in the last hour.
The daemon never follows a symbolic link, never enters another filesystem
mounted inside the directory, and never enters a recycle bin. It walks each
folder once a minute.

The size is at least 1 GiB. A folder cannot be the root directory (/), or
hold your home directory. A mount point under the root is a folder like any
other: a /tmp on its own filesystem can be capped. No folder is capped until
you add one.`,
}

var configFolderAddCmd = &cobra.Command{
	Use:   "add <dir> <size>",
	Short: "Keep a directory under a size",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := filepath.Abs(args[0])
		if err != nil {
			return err
		}
		del, _ := cmd.Flags().GetBool("delete")
		f := daemon.Folder{Dir: dir, Max: args[1], Delete: del}
		if err := f.Validate(); err != nil {
			return err
		}
		s, err := recycler.LoadDaemonSettings()
		if err != nil {
			return err
		}
		if err := recycler.SaveDaemonSettings(s.WithFolder(f)); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "keeping %s; a running daemon reads it on its next tick\n", f)
		return nil
	},
}

var configFolderRemoveCmd = &cobra.Command{
	Use:   "remove <dir>",
	Short: "Stop keeping a directory under a size",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := filepath.Abs(args[0])
		if err != nil {
			return err
		}
		s, err := recycler.LoadDaemonSettings()
		if err != nil {
			return err
		}
		kept := s.WithoutFolder(dir)
		if len(kept.Folders) == len(s.Folders) {
			return fmt.Errorf("%s is not a capped folder", dir)
		}
		if err := recycler.SaveDaemonSettings(kept); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "no longer keeping %s under a size\n", dir)
		return nil
	},
}

var configDiscardCmd = &cobra.Command{
	Use:   "discard",
	Short: "Name paths nothing is kept from",
	Long: `Name paths whose recycled files are never kept. Recycling a path that a
pattern matches, or anything under such a path, deletes it permanently instead
of moving it to the bin. This is for what a command rebuilds: build output,
dependency folders, caches.

  recycler config discard add node_modules
  recycler config discard add '~/src/*/target'
  recycler config discard add '/var/tmp/build-*'
  recycler config discard add '*.pyc'
  recycler config discard remove node_modules

A pattern that starts with / or ~ is a full path. Any other pattern matches at
any depth, so "node_modules" is every directory of that name. In a pattern:

  *     any run of characters inside one name
  ?     one character
  [a-z] one character of a set
  **    any number of directories, none included

Quote a pattern, or the shell expands it first. A pattern that matches your
home directory, or a directory that holds it, is refused. Each delete is
reported on standard error, and --quiet does not hide it.

The patterns are the "discard" list of the settings file, which "recycler
config" names. No path is discarded until you add a pattern.`,
}

var configDiscardAddCmd = &cobra.Command{
	Use:   "add <pattern>",
	Short: "Keep nothing recycled from the paths a pattern matches",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := daemon.ValidateDiscard(args[0]); err != nil {
			return err
		}
		s, err := recycler.LoadDaemonSettings()
		if err != nil {
			return err
		}
		if err := recycler.SaveDaemonSettings(s.WithDiscard(args[0])); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "a recycle from %s now deletes permanently\n", args[0])
		return nil
	},
}

var configDiscardRemoveCmd = &cobra.Command{
	Use:   "remove <pattern>",
	Short: "Recycle from the paths a pattern matches again",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := recycler.LoadDaemonSettings()
		if err != nil {
			return err
		}
		kept := s.WithoutDiscard(args[0])
		if len(kept.Discard) == len(s.Discard) {
			return fmt.Errorf("%s is not a discard pattern", args[0])
		}
		if err := recycler.SaveDaemonSettings(kept); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "a recycle from %s goes to the bin again\n", args[0])
		return nil
	},
}

func init() {
	configDiscardCmd.AddCommand(configDiscardAddCmd)
	configDiscardCmd.AddCommand(configDiscardRemoveCmd)
	configCmd.AddCommand(configDiscardCmd)
	configFolderAddCmd.Flags().Bool("delete", false, "delete the files permanently instead of recycling them")
	configFolderCmd.AddCommand(configFolderAddCmd)
	configFolderCmd.AddCommand(configFolderRemoveCmd)
	configCmd.AddCommand(configFolderCmd)
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configUnsetCmd)
	rootCmd.AddCommand(configCmd)
}
