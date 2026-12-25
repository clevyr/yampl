package config

import (
	"errors"
	"strings"

	"gabe565.com/utils/slogx"
	"github.com/clevyr/yampl/internal/config/flag"
	"github.com/spf13/cobra"
)

func (c *Config) RegisterCompletions(cmd *cobra.Command) {
	if err := errors.Join(
		cmd.RegisterFlagCompletionFunc(InplaceFlag, BoolCompletion),
		cmd.RegisterFlagCompletionFunc(PrefixFlag, cobra.NoFileCompletions),
		cmd.RegisterFlagCompletionFunc(LeftDelimFlag, cobra.NoFileCompletions),
		cmd.RegisterFlagCompletionFunc(RightDelimFlag, cobra.NoFileCompletions),
		cmd.RegisterFlagCompletionFunc(IndentFlag, cobra.NoFileCompletions),
		cmd.RegisterFlagCompletionFunc(IgnoreUnsetErrorsFlag, BoolCompletion),
		cmd.RegisterFlagCompletionFunc(IgnoreTemplateErrorsFlag, BoolCompletion),
		cmd.RegisterFlagCompletionFunc(StripFlag, BoolCompletion),
		cmd.RegisterFlagCompletionFunc(AllowFlag, cobra.FixedCompletions(
			append(flag.AllowStrings(), strings.Join(flag.AllowStrings(), ",")), cobra.ShellCompDirectiveNoFileComp,
		)),
		cmd.RegisterFlagCompletionFunc(LogLevelFlag,
			func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
				return slogx.LevelStrings(), cobra.ShellCompDirectiveNoFileComp
			},
		),
		cmd.RegisterFlagCompletionFunc(LogFormatFlag,
			func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
				return slogx.FormatStrings(), cobra.ShellCompDirectiveNoFileComp
			},
		),
	); err != nil {
		panic(err)
	}
}

func BoolCompletion(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	return []string{"true", "false"}, cobra.ShellCompDirectiveNoFileComp
}
