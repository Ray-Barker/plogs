package plogs

import (
	"bufio"
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/kha7iq/pl/internal/client"
	clr "github.com/kha7iq/pl/internal/colors"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// LogOptions holds the log options for GetPodLogs.
type LogOptions struct {
	Namespace     string
	Label         string
	PodName       string
	ContainerName string
	Follow        bool
	TailLines     int64
	HighlightWord string
	Timestamps    bool
	SinceTime     string
	Previous      bool
}

// logs retrieves and streams logs for the specified pod and container.
func logs(cs *client.Set, podName, containerName string, opts *LogOptions, wg *sync.WaitGroup) error {
	defer wg.Done()

	// Define pod log options for streaming logs.
	podLogOpts := corev1.PodLogOptions{
		Follow:    opts.Follow,
		Container: containerName,
		Timestamps: opts.Timestamps,
		Previous: opts.Previous,
	}
	if opts.SinceTime != "" {
		duration, err := time.ParseDuration(opts.SinceTime)
		if err != nil {
			return err
		}
		t := metav1.Now().Add(-duration)
		metaT := metav1.NewTime(t)
		podLogOpts.SinceTime = &metaT
	}

	if opts.TailLines > 0 {
		podLogOpts.TailLines = &opts.TailLines
	}

	// Get logs stream for the specified pod and container.
	podLogs, err := cs.CoreV1Interface.Pods(opts.Namespace).GetLogs(podName, &podLogOpts).Stream(context.Background())
	if err != nil {
		return fmt.Errorf("failed to get logs for %s: %v", podName, err)
	}
	defer podLogs.Close()

	reader := bufio.NewScanner(podLogs)
	for reader.Scan() {
		line := reader.Text()

		// Highlight word in the log line.
		if len(opts.HighlightWord) > 0 {
			line = clr.Highlight(line, opts.HighlightWord)
		}

		// Apply log level colors to the log line.
		line = clr.ColorizeLogLevels(line)

		// Print the log line with appropriate formatting.
		if len(opts.Label) > 0 {
			fmt.Printf("%v %v\n", clr.Cyan+podName+clr.Reset, line)
		} else {
			fmt.Println(line)
		}
	}
	time.Sleep(1 * time.Millisecond)

	return nil
}

// GetPodLogs fetches logs for the specified pod(s) based on label selector or single pod name.
func GetPodLogs(cs *client.Set, opts *LogOptions, wg *sync.WaitGroup) error {
	podListOps := metav1.ListOptions{}
	if len(opts.Label) > 0 {
		podListOps.LabelSelector = opts.Label
	}

	// Fetch pods based on the provided namespace and label selector.
	pods, err := cs.Pods(opts.Namespace).List(context.Background(), podListOps)
	if err != nil {
		return fmt.Errorf("failed to get pods from cluster with labels: %v", err)
	}

	if len(opts.Label) > 0 {
		// Iterate over pods and stream logs for each one with a matching label.
		for _, pod := range pods.Items {
			containerName := pod.Spec.Containers[0].Name
			fmt.Printf("Pod: %s | Container: %v \n", clr.DimYellow+pod.Name+clr.Reset, clr.DimYellow+containerName+clr.Reset)
			wg.Add(1)
			go logs(cs, pod.Name, containerName, opts, wg)
		}

	} else {
		// If label is not set, stream logs for the specified single pod.
		if len(opts.ContainerName) <= 0 {
			containerName, err := getFirstContainerName(cs, opts.Namespace, opts.PodName)
			if err != nil {
				return fmt.Errorf("failed to get container name: %v", err)
			}
			opts.ContainerName = containerName
		}
		wg.Add(1)
		go logs(cs, opts.PodName, opts.ContainerName, opts, wg)
	}
	return nil
}

// getFirstContainerName retrieves the first container name from the specified pod.
func getFirstContainerName(cs *client.Set, namespace, podName string) (string, error) {
	pod, err := cs.Pods(namespace).Get(context.Background(), podName, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("failed to get pod %s in namespace %s: %v", podName, namespace, err)
	}

	if len(pod.Spec.Containers) == 0 {
		return "", fmt.Errorf("pod %s in namespace %s has no containers", podName, namespace)
	}
	return pod.Spec.Containers[0].Name, nil
}
