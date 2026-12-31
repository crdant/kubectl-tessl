// Package cmd holds the kubectl-tessl commands.
package cmd

import (
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericclioptions"
	"k8s.io/cli-runtime/pkg/genericiooptions"
	"k8s.io/client-go/kubernetes"

	"github.com/crdant/kubectl-tessl/internal/tessl"
)

type options struct {
	kube    *genericclioptions.ConfigFlags
	streams genericiooptions.IOStreams
	output  string
}

// NewRoot returns the `kubectl tessl` command.
func NewRoot(streams genericiooptions.IOStreams) *cobra.Command {
	o := &options{
		kube:    genericclioptions.NewConfigFlags(true),
		streams: streams,
	}
	root := &cobra.Command{
		Use:   "kubectl-tessl",
		Short: "Connect Tessl worker pods to the Tessl runs they belong to",
		Long: `kubectl tessl links the pods a Tessl customer controller runs work in to
the Tessl runs behind them: which project, environment and action a pod is
working for, who asked for it, and how the run is going.

Worker pods are found by their tessl.io/* labels in every namespace, unless
you name one with -n.

Tessl credentials come from TESSL_TOKEN when it is set, otherwise from your
Tessl CLI login. An expired login is not refreshed here: run ` + "`tessl whoami`" + `
to refresh it.`,
		Version:       resolveVersion(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(streams.Out)
	root.SetErr(streams.ErrOut)
	o.kube.AddFlags(root.PersistentFlags())

	root.AddCommand(newRunsCmd(o), newDescribeCmd(o), newLogsCmd(o))
	return root
}

func (o *options) clientset() (kubernetes.Interface, error) {
	cfg, err := o.kube.ToRESTConfig()
	if err != nil {
		return nil, err
	}
	return kubernetes.NewForConfig(cfg)
}

// namespace is the namespace given with -n, or empty for every namespace.
// The kubeconfig context's default namespace is ignored on purpose: worker
// pods live in the runs namespace the chart creates, wherever you usually work.
func (o *options) namespace() string {
	if o.kube.Namespace == nil {
		return ""
	}
	return *o.kube.Namespace
}

func (o *options) tesslClient() (*tessl.Client, error) {
	creds, err := tessl.ResolveCredentials()
	if err != nil {
		return nil, err
	}
	return tessl.NewClient(creds), nil
}
