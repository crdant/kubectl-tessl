package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/util/duration"

	"github.com/crdant/kubectl-tessl/internal/kube"
	"github.com/crdant/kubectl-tessl/internal/tessl"
)

type description struct {
	Ref       string           `json:"ref"`
	OwnerKind string           `json:"ownerKind,omitempty"`
	OwnerID   string           `json:"ownerId,omitempty"`
	Pods      []kube.WorkerPod `json:"pods"`
	Run       *tessl.LaunchRun `json:"run,omitempty"`
	RunError  string           `json:"runError,omitempty"`
}

func newDescribeCmd(o *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "describe POD|JOB|RUN_ID|ATTEMPT_ID",
		Short: "Show the Tessl run behind a worker pod, and the pods behind a run",
		Long: `Show the Tessl run behind a worker pod, and the pods behind a run.

The argument can be a worker pod's or Job's name, a Tessl run id (the
tessl.io/owner-id label) or an attempt id. A run id still resolves after its
pods are gone.`,
		Example: `  kubectl tessl describe tessl-run-fecd08ff49bbc24df161f374ab1e54f2ec68e081-x7k2p
  kubectl tessl describe 01a2c40b-69d8-753b-b1e0-d268d969b8b6`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return o.describe(cmd.Context(), args[0])
		},
	}
	cmd.Flags().StringVarP(&o.output, "output", "o", "", "Output format: json, or empty for text")
	return cmd
}

func (o *options) describe(ctx context.Context, ref string) error {
	if o.output != "" && o.output != "json" {
		return fmt.Errorf("unknown output format %q", o.output)
	}
	cs, err := o.clientset()
	if err != nil {
		return err
	}
	pods, err := kube.Find(ctx, cs, o.namespace(), ref)
	if err != nil {
		return err
	}
	d := description{Ref: ref, Pods: pods}

	// Every attempt of one run carries the same owner. With no pods, the
	// reference may be a run whose pods are gone: try it as a launch run.
	runID := ref
	if len(pods) > 0 {
		d.OwnerKind, d.OwnerID = pods[0].OwnerKind, pods[0].OwnerID
		runID = d.OwnerID
	} else if !uuidPattern.MatchString(ref) {
		// Tessl ids are UUIDs: anything else was a pod, Job or attempt name.
		return fmt.Errorf("%q matches no Tessl worker pod or Job in the cluster", ref)
	}

	switch {
	case len(pods) > 0 && d.OwnerKind != kube.OwnerLaunch:
		d.RunError = fmt.Sprintf("looking up a %s owner in Tessl is not supported yet", d.OwnerKind)
	default:
		client, err := o.tesslClient()
		if err != nil {
			d.RunError = err.Error()
			break
		}
		run, err := client.LaunchRun(ctx, runID)
		switch {
		case err == nil:
			d.Run = run
			d.OwnerKind, d.OwnerID = kube.OwnerLaunch, run.ID
			if len(pods) == 0 {
				// The run id matched no pod by name; look again by owner.
				if d.Pods, err = kube.Find(ctx, cs, o.namespace(), run.ID); err != nil {
					return err
				}
			}
		case len(pods) == 0 && errors.Is(err, tessl.ErrNotFound):
			return fmt.Errorf("%q matches no Tessl worker pod, Job, attempt or launch run", ref)
		default:
			d.RunError = err.Error()
		}
	}

	if o.output == "json" {
		enc := json.NewEncoder(o.streams.Out)
		enc.SetIndent("", "  ")
		return enc.Encode(d)
	}
	return printDescription(o.streams.Out, d)
}

func printDescription(out io.Writer, d description) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	now := time.Now()

	fmt.Fprintln(w, "Tessl run:")
	if r := d.Run; r != nil {
		fmt.Fprintf(w, "  ID:\t%s\n", r.ID)
		fmt.Fprintf(w, "  Kind:\t%s\n", d.OwnerKind)
		fmt.Fprintf(w, "  Label:\t%s\n", orDash(r.Label))
		fmt.Fprintf(w, "  Status:\t%s\n", r.Status)
		if r.Phase != nil {
			fmt.Fprintf(w, "  Phase:\t%s\n", *r.Phase)
		}
		fmt.Fprintf(w, "  Project:\t%s\n", namedOrDash(r.Project))
		fmt.Fprintf(w, "  Environment:\t%s\n", namedOrDash(r.Environment))
		fmt.Fprintf(w, "  Controller:\t%s\n", orDash(r.Controller))
		fmt.Fprintf(w, "  Requested by:\t%s\n", requester(r.RequestedBy))
		if r.CreatedByProjectAutomation != nil {
			fmt.Fprintf(w, "  Started by:\t%s automation\n", r.CreatedByProjectAutomation.Name)
		}
		if r.ScheduledRunID != nil {
			fmt.Fprintf(w, "  Scheduled run:\t%s\n", *r.ScheduledRunID)
		}
		fmt.Fprintf(w, "  Created:\t%s (%s ago)\n", r.CreatedAt.Local().Format(time.RFC3339), duration.HumanDuration(now.Sub(r.CreatedAt)))
		fmt.Fprintf(w, "  Updated:\t%s (%s ago)\n", r.UpdatedAt.Local().Format(time.RFC3339), duration.HumanDuration(now.Sub(r.UpdatedAt)))
		fmt.Fprintf(w, "  API:\t%s\n", r.Self)
	} else {
		fmt.Fprintf(w, "  ID:\t%s\n", orDash(d.OwnerID))
		fmt.Fprintf(w, "  Kind:\t%s\n", orDash(d.OwnerKind))
		fmt.Fprintf(w, "  Details:\tunavailable: %s\n", d.RunError)
	}

	fmt.Fprintln(w)
	if len(d.Pods) == 0 {
		fmt.Fprintln(w, "Pods:\tnone in the cluster (finished pods are removed after the chart's TTL)")
		return w.Flush()
	}
	fmt.Fprintln(w, "Pods:")
	for _, p := range d.Pods {
		fmt.Fprintf(w, "  %s/%s\n", p.Namespace, p.Name)
		fmt.Fprintf(w, "    Phase:\t%s\n", p.Phase)
		fmt.Fprintf(w, "    Age:\t%s\n", duration.HumanDuration(now.Sub(p.Created)))
		fmt.Fprintf(w, "    Node:\t%s\n", orDash(p.Node))
		fmt.Fprintf(w, "    Restarts:\t%d\n", p.Restarts)
		fmt.Fprintf(w, "    Job:\t%s\n", orDash(p.JobName))
		fmt.Fprintf(w, "    Attempt:\t%s\n", orDash(p.AttemptID))
		fmt.Fprintf(w, "    Controller ID:\t%s\n", orDash(p.ControllerID))
	}
	return w.Flush()
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func namedOrDash(n *tessl.Named) string {
	if n == nil {
		return "-"
	}
	return n.Name
}

func requester(r *tessl.Requester) string {
	switch {
	case r == nil:
		return "-"
	case r.Login != "" && r.Provider != "":
		return fmt.Sprintf("%s (%s)", r.Login, r.Provider)
	case r.Login != "":
		return r.Login
	default:
		return r.Kind
	}
}
