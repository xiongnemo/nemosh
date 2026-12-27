package runtime

import (
	"bytes"
	"context"
	"fmt"
)

func (r *Runtime) runPipeline(ctx context.Context, args []string) int {
	commands, err := splitPipeline(args)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
		return 2
	}
	if len(commands) == 1 {
		return r.runCommandWithLeadingAssignments(ctx, commands[0])
	}
	input := r.streams.Stdin
	status := 0
	pipefailStatus := 0
	for i, command := range commands {
		last := i == len(commands)-1
		streams := r.streams
		streams.Stdin = input
		var output bytes.Buffer
		if !last {
			streams.Stdout = &output
		}
		stage, err := r.snapshot(ctx)
		if err != nil {
			fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
			return 1
		}
		stage, err = stage.withStreams(streams)
		if err != nil {
			fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
			return 1
		}
		status = stage.runCommandWithLeadingAssignments(ctx, command)
		stage.jobScope.cancelAndDrain()
		if err := stage.fds.closeAll(); err != nil && status == 0 {
			fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
			return 1
		}
		if status != 0 {
			pipefailStatus = status
		}
		input = bytes.NewReader(output.Bytes())
	}
	if r.options.pipefail {
		return pipefailStatus
	}
	return status
}

func splitPipeline(args []string) ([][]string, error) {
	commands := [][]string{{}}
	for _, arg := range args {
		if arg == "|" {
			if len(commands[len(commands)-1]) == 0 {
				return nil, fmt.Errorf("empty command in pipeline")
			}
			commands = append(commands, []string{})
			continue
		}
		commands[len(commands)-1] = append(commands[len(commands)-1], arg)
	}
	if len(commands[len(commands)-1]) == 0 {
		return nil, fmt.Errorf("empty command in pipeline")
	}
	return commands, nil
}
