package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/util/duration"

	"github.com/crdant/kubectl-tessl/internal/kube"
	"github.com/crdant/kubectl-tessl/internal/tessl"
)

type podWithRun struct {
	Pod kube.WorkerPod   `json:"pod"`
	Run *tessl.LaunchRun `json:"run,omitempty"`
	// RunError says why the run couldn't be read, when it couldn't.
	RunError string `json:"runError,omitempty"`
}

func newRunsCmd(o *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "runs",
		Short: "List worker pods with the Tessl runs they belong to",
		Example: `  kubectl tessl runs
  kubectl tessl runs -n shortrib-labs-runs -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return o.runs(cmd.Context())
		},
	}
	cmd.Flags().StringVarP(&o.output, "output", "o", "", "Output format: json, or empty for a table")
	return cmd
}

func (o *options) runs(ctx context.Context) error {
	cs, err := o.clientset()
	if err != nil {
		return err
	}
	pods, err := kube.ListWorkerPods(ctx, cs, o.namespace())
	if err != nil {
		return err
	}
	rows := o.withRuns(ctx, pods)

	if o.output == "json" {
		enc := json.NewEncoder(o.streams.Out)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	if o.output != "" {
		return fmt.Errorf("unknown output format %q", o.output)
	}
	if len(rows) == 0 {
		fmt.Fprintln(o.streams.ErrOut, "No Tessl worker pods found.")
		return nil
	}

	w := tabwriter.NewWriter(o.streams.Out, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "NAMESPACE\tPOD\tKIND\tPHASE\tAGE\tRUN STATUS\tPROJECT\tLABEL")
	now := time.Now()
	for _, r := range rows {
		status, project, label := "-", "-", "-"
		if r.Run != nil {
			status = r.Run.Status
			label = r.Run.Label
			if r.Run.Project != nil {
				project = r.Run.Project.Name
			}
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.Pod.Namespace, r.Pod.Name, r.Pod.OwnerKind, r.Pod.Phase,
			duration.HumanDuration(now.Sub(r.Pod.Created)), status, project, label)
	}
	return w.Flush()
}

// withRuns looks up the Tessl run behind each launch pod, once per run. A
// failure to reach Tessl is reported once and leaves the Kubernetes columns.
func (o *options) withRuns(ctx context.Context, pods []kube.WorkerPod) []podWithRun {
	rows := make([]podWithRun, len(pods))
	for i, p := range pods {
		rows[i].Pod = p
	}
	client, err := o.tesslClient()
	if err != nil {
		fmt.Fprintf(o.streams.ErrOut, "Showing Kubernetes details only: %v\n", err)
		return rows
	}
	cache := map[string]podWithRun{}
	for i, p := range pods {
		if p.OwnerKind != kube.OwnerLaunch || p.OwnerID == "" {
			continue
		}
		cached, ok := cache[p.OwnerID]
		if !ok {
			run, err := client.LaunchRun(ctx, p.OwnerID)
			cached = podWithRun{Run: run}
			if err != nil {
				cached.RunError = err.Error()
			}
			cache[p.OwnerID] = cached
		}
		rows[i].Run, rows[i].RunError = cached.Run, cached.RunError
	}
	return rows
}
