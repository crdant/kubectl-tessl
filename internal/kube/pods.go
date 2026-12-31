// Package kube finds the pods a Tessl customer controller runs work in.
package kube

import (
	"context"
	"sort"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// Labels the controller puts on every worker Job and its pods.
const (
	LabelOwnerKind    = "tessl.io/owner-kind"
	LabelOwnerID      = "tessl.io/owner-id"
	LabelAttemptID    = "tessl.io/attempt-id"
	LabelControllerID = "tessl.io/controller-id"
	LabelOrgID        = "tessl.io/org-id"
	labelJobName      = "job-name"
)

// Owner kinds, as the controller labels them.
const (
	OwnerLaunch     = "launch"
	OwnerEvalSolve  = "eval_solution"
	OwnerCodeReview = "code_review_run"
)

// WorkerPod is a pod running one attempt of Tessl work.
type WorkerPod struct {
	Namespace    string    `json:"namespace"`
	Name         string    `json:"name"`
	JobName      string    `json:"job"`
	Phase        string    `json:"phase"`
	Node         string    `json:"node"`
	Restarts     int32     `json:"restarts"`
	Created      time.Time `json:"created"`
	OwnerKind    string    `json:"ownerKind"`
	OwnerID      string    `json:"ownerId"`
	AttemptID    string    `json:"attemptId"`
	ControllerID string    `json:"controllerId"`
	OrgID        string    `json:"orgId"`
	// MainContainer is the worker container, as opposed to its init container.
	MainContainer string `json:"-"`
}

// ListWorkerPods lists worker pods in namespace, or in every namespace when
// namespace is empty, oldest first.
func ListWorkerPods(ctx context.Context, cs kubernetes.Interface, namespace string) ([]WorkerPod, error) {
	list, err := cs.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: LabelOwnerKind})
	if err != nil {
		return nil, err
	}
	pods := make([]WorkerPod, 0, len(list.Items))
	for i := range list.Items {
		pods = append(pods, workerPod(&list.Items[i]))
	}
	sort.Slice(pods, func(i, j int) bool { return pods[i].Created.Before(pods[j].Created) })
	return pods, nil
}

// Find returns the worker pods ref names: a pod or Job name, a run (owner) id
// or an attempt id. A pod name is looked up in namespace when one is given;
// everything else is matched across the pods ListWorkerPods returns.
func Find(ctx context.Context, cs kubernetes.Interface, namespace, ref string) ([]WorkerPod, error) {
	if namespace != "" {
		pod, err := cs.CoreV1().Pods(namespace).Get(ctx, ref, metav1.GetOptions{})
		if err == nil && pod.Labels[LabelOwnerKind] != "" {
			return []WorkerPod{workerPod(pod)}, nil
		}
		if err != nil && !apierrors.IsNotFound(err) {
			return nil, err
		}
	}
	all, err := ListWorkerPods(ctx, cs, namespace)
	if err != nil {
		return nil, err
	}
	var found []WorkerPod
	for _, p := range all {
		if p.Name == ref || p.JobName == ref || p.OwnerID == ref || p.AttemptID == ref {
			found = append(found, p)
		}
	}
	return found, nil
}

func workerPod(pod *corev1.Pod) WorkerPod {
	var restarts int32
	for _, s := range pod.Status.ContainerStatuses {
		restarts += s.RestartCount
	}
	main := ""
	if len(pod.Spec.Containers) > 0 {
		main = pod.Spec.Containers[0].Name
	}
	return WorkerPod{
		Namespace:     pod.Namespace,
		Name:          pod.Name,
		JobName:       pod.Labels[labelJobName],
		Phase:         string(pod.Status.Phase),
		Node:          pod.Spec.NodeName,
		Restarts:      restarts,
		Created:       pod.CreationTimestamp.Time,
		OwnerKind:     pod.Labels[LabelOwnerKind],
		OwnerID:       pod.Labels[LabelOwnerID],
		AttemptID:     pod.Labels[LabelAttemptID],
		ControllerID:  pod.Labels[LabelControllerID],
		OrgID:         pod.Labels[LabelOrgID],
		MainContainer: main,
	}
}
