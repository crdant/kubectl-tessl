package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"

	"github.com/crdant/kubectl-tessl/internal/kube"
	"github.com/crdant/kubectl-tessl/internal/tessl"
)

type logsOptions struct {
	follow    bool
	full      bool
	raw       bool
	worker    bool
	tail      int64
	container string
}

// pollInterval matches the run page's: how often a followed feed asks for
// new events.
const pollInterval = 1500 * time.Millisecond

func newLogsCmd(o *options) *cobra.Command {
	lo := &logsOptions{}
	cmd := &cobra.Command{
		Use:   "logs POD|JOB|RUN_ID|ATTEMPT_ID",
		Short: "Print a Tessl run's log, as the run page in Tessl shows it",
		Long: `Print a Tessl run's log, as the run page in Tessl shows it: the recipe's
tasks, the agent's messages and tool calls, and how the run ended.

The log comes from Tessl, not from the pod, so it is there after the pod is
gone. --worker prints the worker pod's own Kubernetes log instead, which
holds the controller's bootstrap and runner output rather than the agent's.`,
		Example: `  kubectl tessl logs 01a2c40b-69d8-753b-b1e0-d268d969b8b6
  kubectl tessl logs tessl-run-fecd08ff49bbc24df161f374ab1e54f2ec68e081-x7k2p -f
  kubectl tessl logs 01a2c40b-69d8-753b-b1e0-d268d969b8b6 --raw | jq .`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if lo.worker {
				return o.workerLogs(cmd.Context(), args[0], lo)
			}
			return o.runLogs(cmd.Context(), args[0], lo)
		},
	}
	cmd.Flags().BoolVarP(&lo.follow, "follow", "f", false, "Keep printing new events until the run finishes")
	cmd.Flags().BoolVar(&lo.full, "full", false, "Print tool input and results whole instead of their first lines")
	cmd.Flags().BoolVar(&lo.raw, "raw", false, "Print the events as JSON lines, as Tessl stores them")
	cmd.Flags().BoolVar(&lo.worker, "worker", false, "Print the worker pod's Kubernetes log instead")
	cmd.Flags().Int64Var(&lo.tail, "tail", -1, "With --worker: lines from the end to show; -1 for all")
	cmd.Flags().StringVarP(&lo.container, "container", "c", "", "With --worker: container to read; defaults to the worker, not its install-worker init container")
	return cmd
}

func (o *options) runLogs(ctx context.Context, ref string, lo *logsOptions) error {
	runID, err := o.resolveLaunchRun(ctx, ref)
	if err != nil {
		return err
	}
	client, err := o.tesslClient()
	if err != nil {
		return err
	}
	r := &tessl.Renderer{Out: o.streams.Out, Full: lo.full}

	cursor := ""
	for {
		page, err := client.LaunchRunEvents(ctx, runID, cursor, tessl.MaxEventPage)
		if err != nil {
			if errors.Is(err, tessl.ErrNotFound) {
				return fmt.Errorf("launch run %s: %w", runID, err)
			}
			return err
		}
		switch page.State {
		case "gap":
			fmt.Fprintln(o.streams.ErrOut, "Tessl reports a gap in this run's events; some are missing.")
		case "unavailable":
			if !lo.follow {
				return fmt.Errorf("Tessl has no events for run %s yet", runID)
			}
		}
		if page.MissedEvents > 0 {
			fmt.Fprintf(o.streams.ErrOut, "%d events were dropped before they could be read; the run's archive has them once it finishes.\n", page.MissedEvents)
		}
		for _, e := range page.Events {
			if lo.raw {
				fmt.Fprintln(o.streams.Out, string(e))
			} else {
				r.Render(e)
			}
		}
		if page.NextCursor != nil {
			cursor = *page.NextCursor
		}

		switch {
		case page.Complete:
			return nil
		case page.HasMore:
			continue
		case !lo.follow:
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(pollInterval):
		}
	}
}

// resolveLaunchRun finds the launch run a reference names: the owner of the
// worker pods it matches, or the reference itself when it is a run id.
func (o *options) resolveLaunchRun(ctx context.Context, ref string) (string, error) {
	cs, err := o.clientset()
	if err != nil {
		return "", err
	}
	pods, err := kube.Find(ctx, cs, o.namespace(), ref)
	if err != nil {
		return "", err
	}
	if len(pods) > 0 {
		p := pods[len(pods)-1]
		if p.OwnerKind != kube.OwnerLaunch {
			return "", fmt.Errorf("%s/%s runs a %s; only launch runs have a log in Tessl so far (try --worker)", p.Namespace, p.Name, p.OwnerKind)
		}
		return p.OwnerID, nil
	}
	if uuidPattern.MatchString(ref) {
		return ref, nil
	}
	return "", fmt.Errorf("%q matches no Tessl worker pod or Job in the cluster", ref)
}

func (o *options) workerLogs(ctx context.Context, ref string, lo *logsOptions) error {
	cs, err := o.clientset()
	if err != nil {
		return err
	}
	pods, err := kube.Find(ctx, cs, o.namespace(), ref)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return fmt.Errorf("%q matches no Tessl worker pod in the cluster; finished pods are removed after the chart's TTL", ref)
	}
	pod := pods[len(pods)-1] // ListWorkerPods sorts oldest first.

	opts := &corev1.PodLogOptions{Follow: lo.follow, Container: lo.container}
	if opts.Container == "" {
		opts.Container = pod.MainContainer
	}
	if lo.tail >= 0 {
		opts.TailLines = &lo.tail
	}
	if len(pods) > 1 {
		fmt.Fprintf(o.streams.ErrOut, "%d pods match; showing the newest, %s/%s\n", len(pods), pod.Namespace, pod.Name)
	}

	stream, err := cs.CoreV1().Pods(pod.Namespace).GetLogs(pod.Name, opts).Stream(ctx)
	if err != nil {
		return err
	}
	defer stream.Close()
	_, err = io.Copy(o.streams.Out, stream)
	return err
}
