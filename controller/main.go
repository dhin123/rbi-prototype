package main

import (
	"context"
	"fmt"
	"log"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
)

var (
	rbiSessionGVR = schema.GroupVersionResource{
		Group:    "versa.io",
		Version:  "v1",
		Resource: "rbisessions",
	}
)

type RBISessionController struct {
	dynamicClient dynamic.Interface
	clientset     *kubernetes.Clientset
	namespace     string
}

func NewRBISessionController(namespace string) (*RBISessionController, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to get in-cluster config: %v", err)
	}

	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create dynamic client: %v", err)
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create clientset: %v", err)
	}

	return &RBISessionController{
		dynamicClient: dynamicClient,
		clientset:     clientset,
		namespace:     namespace,
	}, nil
}

func (c *RBISessionController) Run(stopCh <-chan struct{}) {
	log.Println("Starting RBI Session Controller")

	// Create informer
	informer := cache.NewSharedInformer(
		&cache.ListWatch{
			ListFunc: func(options metav1.ListOptions) (runtime.Object, error) {
				return c.dynamicClient.Resource(rbiSessionGVR).Namespace(c.namespace).List(context.Background(), options)
			},
			WatchFunc: func(options metav1.ListOptions) (watch.Interface, error) {
				return c.dynamicClient.Resource(rbiSessionGVR).Namespace(c.namespace).Watch(context.Background(), options)
			},
		},
		nil,
		0,
	)

	informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    c.onAdd,
		UpdateFunc: c.onUpdate,
		DeleteFunc: c.onDelete,
	})

	go informer.Run(stopCh)

	if !cache.WaitForCacheSync(stopCh, informer.HasSynced) {
		log.Fatal("Timed out waiting for caches to sync")
	}

	log.Println("RBI Session Controller synced and running")
	<-stopCh
}

func (c *RBISessionController) onAdd(obj interface{}) {
	unstructured := obj.(map[string]interface{})
	name := unstructured["metadata"].(map[string]interface{})["name"].(string)
	spec := unstructured["spec"].(map[string]interface{})

	log.Printf("RBI Session added: %s", name)

	// Create isolated browser pod
	if err := c.createBrowserPod(name, spec); err != nil {
		log.Printf("Error creating browser pod for session %s: %v", name, err)
		c.updateSessionStatus(name, "Failed", "", err.Error())
		return
	}

	// Update status
	sessionID := fmt.Sprintf("session-%s-%d", name, time.Now().Unix())
	c.updateSessionStatus(name, "Running", sessionID, "")
}

func (c *RBISessionController) onUpdate(oldObj, newObj interface{}) {
	newUnstructured := newObj.(map[string]interface{})
	name := newUnstructured["metadata"].(map[string]interface{})["name"].(string)
	log.Printf("RBI Session updated: %s", name)
}

func (c *RBISessionController) onDelete(obj interface{}) {
	unstructured := obj.(map[string]interface{})
	name := unstructured["metadata"].(map[string]interface{})["name"].(string)
	log.Printf("RBI Session deleted: %s", name)

	// Clean up browser pod
	podName := fmt.Sprintf("rbi-browser-%s", name)
	if err := c.clientset.CoreV1().Pods(c.namespace).Delete(context.Background(), podName, metav1.DeleteOptions{}); err != nil {
		if !errors.IsNotFound(err) {
			log.Printf("Error deleting pod %s: %v", podName, err)
		}
	}
}

func (c *RBISessionController) createBrowserPod(sessionName string, spec map[string]interface{}) error {
	userId := spec["userId"].(string)
	targetUrl := spec["targetUrl"].(string)

	// Extract resource requirements
	cpuReq := "500m"
	memReq := "512Mi"
	if resources, ok := spec["resources"].(map[string]interface{}); ok {
		if cpu, ok := resources["cpu"].(string); ok {
			cpuReq = cpu
		}
		if mem, ok := resources["memory"].(string); ok {
			memReq = mem
		}
	}

	podName := fmt.Sprintf("rbi-browser-%s", sessionName)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      podName,
			Namespace: c.namespace,
			Labels: map[string]string{
				"app":         "rbi-browser",
				"session":     sessionName,
				"user":        userId,
				"managed-by":  "rbi-controller",
			},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:  "browser",
					Image: "browserless/chrome:latest",
					Ports: []corev1.ContainerPort{
						{
							Name:          "vnc",
							ContainerPort: 5900,
						},
						{
							Name:          "http",
							ContainerPort: 3000,
						},
					},
					Env: []corev1.EnvVar{
						{
							Name:  "TARGET_URL",
							Value: targetUrl,
						},
						{
							Name:  "USER_ID",
							Value: userId,
						},
					},
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse(cpuReq),
							corev1.ResourceMemory: resource.MustParse(memReq),
						},
						Limits: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse(cpuReq),
							corev1.ResourceMemory: resource.MustParse(memReq),
						},
					},
				},
			},
			RestartPolicy: corev1.RestartPolicyNever,
		},
	}

	_, err := c.clientset.CoreV1().Pods(c.namespace).Create(context.Background(), pod, metav1.CreateOptions{})
	if err != nil {
		return err
	}

	log.Printf("Created browser pod %s for session %s", podName, sessionName)
	return nil
}

func (c *RBISessionController) updateSessionStatus(name, state, sessionID, message string) {
	ctx := context.Background()
	resource := c.dynamicClient.Resource(rbiSessionGVR).Namespace(c.namespace)

	// Get current resource
	obj, err := resource.Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		log.Printf("Error getting resource %s: %v", name, err)
		return
	}

	// Update status
	status := map[string]interface{}{
		"state":        state,
		"sessionId":    sessionID,
		"lastAccessed": time.Now().Format(time.RFC3339),
	}

	if state == "Running" {
		status["createdAt"] = time.Now().Format(time.RFC3339)
		status["containerName"] = fmt.Sprintf("rbi-browser-%s", name)
	}

	if message != "" {
		status["message"] = message
	}

	unstructured := obj.UnstructuredContent()
	unstructured["status"] = status

	_, err = resource.UpdateStatus(ctx, obj, metav1.UpdateOptions{})
	if err != nil {
		log.Printf("Error updating status for %s: %v", name, err)
	}
}

func main() {
	namespace := "default"
	controller, err := NewRBISessionController(namespace)
	if err != nil {
		log.Fatalf("Failed to create controller: %v", err)
	}

	stopCh := make(chan struct{})
	defer close(stopCh)

	controller.Run(stopCh)
}
