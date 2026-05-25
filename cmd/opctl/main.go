package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"
)

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(addr string) *Client {
	base := addr
	if !strings.HasPrefix(base, "http") {
		base = "http://" + base
	}
	return &Client{
		baseURL: base,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) do(method, path string, body interface{}) (*http.Response, error) {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequest(method, c.baseURL+path, &buf)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.http.Do(req)
}

func (c *Client) get(path string) (*http.Response, error) {
	return c.do("GET", path, nil)
}

func (c *Client) post(path string, body interface{}) (*http.Response, error) {
	return c.do("POST", path, body)
}

func (c *Client) del(path string) (*http.Response, error) {
	return c.do("DELETE", path, nil)
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	addr := os.Getenv("OPS_ADDR")
	if addr == "" {
		addr = "localhost:8080"
	}
	client := NewClient(addr)

	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "app":
		handleApp(client, args)
	case "deploy":
		handleDeploy(client, args)
	case "env":
		handleEnv(client, args)
	case "service":
		handleService(client, args)
	case "secret":
		handleSecret(client, args)
	case "log", "logs":
		handleLogs(client, args)
	case "op", "operation":
		handleOperation(client, args)
	case "status":
		handleStatus(client)
	case "version":
		fmt.Println("ops runtime v0.1.0")
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`Usage: opctl <command> [args]

Commands:
  app create <name>            Create an application
  app list                     List applications
  app inspect <name>           Show application details
  app destroy <name>           Delete an application

  deploy <app> --image <img>   Deploy an application
         --env <env>           Environment (default: production)
         --version <ver>       Version tag

  deploy list <app>            List deployments
  deploy inspect <id>          Show deployment details
  deploy rollback <id>         Rollback to a deployment

  env create <name>            Create environment
  env list                     List environments

  service create <app>         Expose a service
         --port <port>         Container port to expose
         --name <name>         Service name
         --domain <domain>     Custom domain

  service list <app>           List services
  service destroy <app> <id>   Remove a service

  secret set <app> <k>=<v>    Set a secret
  secret list <app>            List secrets
  secret rm <app> <key>        Remove a secret

  logs <app>                   Stream application logs
  logs <app> --tail            Show recent log lines

  operation list <app>         List operations
  operation inspect <id>       Show operation details

  status                       Show runtime status
  version                      Show version
`)
}

func handleApp(client *Client, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: opctl app <create|list|inspect|destroy>")
		os.Exit(1)
	}
	sub := args[0]
	subArgs := args[1:]

	switch sub {
	case "create":
		if len(subArgs) < 1 {
			fmt.Fprintln(os.Stderr, "usage: opctl app create <name>")
			os.Exit(1)
		}
		name := subArgs[0]
		resp, err := client.post("/api/v1/apps", map[string]string{"name": name})
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			printError(resp)
			os.Exit(1)
		}
		var app map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&app)
		fmt.Printf("Created app: %s (%s)\n", app["name"], app["id"])

	case "list":
		resp, err := client.get("/api/v1/apps")
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		var apps []map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&apps)
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "NAME\tID\tCREATED")
		for _, a := range apps {
			fmt.Fprintf(w, "%s\t%s\t%s\n", a["name"], a["id"], a["created_at"])
		}
		w.Flush()

	case "inspect":
		if len(subArgs) < 1 {
			fmt.Fprintln(os.Stderr, "usage: opctl app inspect <name>")
			os.Exit(1)
		}
		resp, err := client.get("/api/v1/apps/" + subArgs[0])
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			printError(resp)
			os.Exit(1)
		}
		var app map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&app)
		printJSON(app)

	case "destroy":
		if len(subArgs) < 1 {
			fmt.Fprintln(os.Stderr, "usage: opctl app destroy <name>")
			os.Exit(1)
		}
		resp, err := client.del("/api/v1/apps/" + subArgs[0])
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			printError(resp)
			os.Exit(1)
		}
		fmt.Printf("Deleted app: %s\n", subArgs[0])

	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n", sub)
		os.Exit(1)
	}
}

func handleDeploy(client *Client, args []string) {
	deployCmd := flag.NewFlagSet("deploy", flag.ExitOnError)
	image := deployCmd.String("image", "", "container image")
	env := deployCmd.String("env", "production", "environment")
	version := deployCmd.String("version", "", "version tag")

	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: opctl deploy <app> [--image <img>] [--env <env>]")
		os.Exit(1)
	}

	if args[0] == "list" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: opctl deploy list <app>")
			os.Exit(1)
		}
		resp, err := client.get("/api/v1/apps/" + args[1] + "/deployments")
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		var deploys []map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&deploys)
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tIMAGE\tSTATUS\tENV\tCREATED")
		for _, d := range deploys {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", d["id"], d["image"], d["status"], d["environment_name"], d["created_at"])
		}
		w.Flush()
		return
	}

	if args[0] == "inspect" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: opctl deploy inspect <id>")
			os.Exit(1)
		}
		resp, err := client.get("/api/v1/deployments/" + args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			printError(resp)
			os.Exit(1)
		}
		var d map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&d)
		printJSON(d)
		return
	}

	if args[0] == "rollback" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: opctl deploy rollback <deployment-id>")
			os.Exit(1)
		}
		resp, err := client.post("/api/v1/deployments/"+args[1]+"/rollback", nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			printError(resp)
			os.Exit(1)
		}
		var op map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&op)
		fmt.Printf("Rollback operation: %s (status: %s)\n", op["id"], op["status"])
		return
	}

	deployCmd.Parse(args[1:])
	appName := args[0]

	body := map[string]interface{}{
		"image": *image,
		"env":   *env,
	}
	if *version != "" {
		body["version"] = *version
	}

	resp, err := client.post("/api/v1/apps/"+appName+"/deploy", body)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		printError(resp)
		os.Exit(1)
	}

	var op map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&op)
	fmt.Printf("Deploy operation: %s (status: %s)\n", op["id"], op["status"])
	id, _ := op["id"].(string)
	fmt.Printf("Use `opctl operation inspect %s` to check status\n", id)
}

func handleEnv(client *Client, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: opctl env <create|list>")
		os.Exit(1)
	}
	sub := args[0]
	switch sub {
	case "create":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: opctl env create <name>")
			os.Exit(1)
		}
		resp, err := client.post("/api/v1/environments", map[string]string{"name": args[1]})
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			printError(resp)
			os.Exit(1)
		}
		fmt.Printf("Created environment: %s\n", args[1])
	case "list":
		resp, err := client.get("/api/v1/environments")
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		var envs []map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&envs)
		for _, e := range envs {
			fmt.Printf("%s\n", e["name"])
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n", sub)
		os.Exit(1)
	}
}

func handleService(client *Client, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: opctl service <create|list|destroy>")
		os.Exit(1)
	}
	sub := args[0]
	subArgs := args[1:]

	switch sub {
	case "create":
		svcCmd := flag.NewFlagSet("service create", flag.ExitOnError)
		port := svcCmd.Int("port", 0, "container port")
		name := svcCmd.String("name", "default", "service name")
		domain := svcCmd.String("domain", "", "custom domain")
		if len(subArgs) < 1 {
			fmt.Fprintln(os.Stderr, "usage: opctl service create <app> --port <port>")
			os.Exit(1)
		}
		svcCmd.Parse(subArgs[1:])
		appName := subArgs[0]
		body := map[string]interface{}{
			"name":   *name,
			"port":   *port,
			"domain": *domain,
		}
		resp, err := client.post("/api/v1/apps/"+appName+"/services", body)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			printError(resp)
			os.Exit(1)
		}
		var svc map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&svc)
		fmt.Printf("Created service: %s (port %v)\n", svc["name"], svc["port"])

	case "list":
		if len(subArgs) < 1 {
			fmt.Fprintln(os.Stderr, "usage: opctl service list <app>")
			os.Exit(1)
		}
		resp, err := client.get("/api/v1/apps/" + subArgs[0] + "/services")
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		var svcs []map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&svcs)
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tNAME\tPORT\tPROTOCOL\tINTERNAL")
		for _, s := range svcs {
			fmt.Fprintf(w, "%s\t%s\t%v\t%s\t%v\n", s["id"], s["name"], s["port"], s["protocol"], s["internal"])
		}
		w.Flush()

	case "destroy":
		if len(subArgs) < 2 {
			fmt.Fprintln(os.Stderr, "usage: opctl service destroy <app> <service-id>")
			os.Exit(1)
		}
		resp, err := client.del("/api/v1/apps/" + subArgs[0] + "/services/" + subArgs[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			printError(resp)
			os.Exit(1)
		}
		fmt.Println("Service deleted")

	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n", sub)
		os.Exit(1)
	}
}

func handleSecret(client *Client, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: opctl secret <set|list|rm>")
		os.Exit(1)
	}
	sub := args[0]
	subArgs := args[1:]

	switch sub {
	case "set":
		if len(subArgs) < 2 {
			fmt.Fprintln(os.Stderr, "usage: opctl secret set <app> <key>=<value>")
			os.Exit(1)
		}
		appName := subArgs[0]
		kv := strings.SplitN(subArgs[1], "=", 2)
		if len(kv) != 2 {
			fmt.Fprintln(os.Stderr, "usage: opctl secret set <app> <key>=<value>")
			os.Exit(1)
		}
		env := "production"
		if len(subArgs) > 2 && subArgs[2] == "--env" {
			if len(subArgs) > 3 {
				env = subArgs[3]
			}
		}
		body := map[string]string{
			"name":  kv[0],
			"value": kv[1],
			"env":   env,
		}
		resp, err := client.post("/api/v1/apps/"+appName+"/secrets", body)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			printError(resp)
			os.Exit(1)
		}
		fmt.Printf("Secret set: %s\n", kv[0])

	case "list":
		if len(subArgs) < 1 {
			fmt.Fprintln(os.Stderr, "usage: opctl secret list <app>")
			os.Exit(1)
		}
		appName := subArgs[0]
		env := "production"
		path := "/api/v1/apps/" + appName + "/secrets?env=" + env
		resp, err := client.get(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		var secrets []map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&secrets)
		for _, s := range secrets {
			fmt.Printf("%s\n", s["name"])
		}

	case "rm":
		if len(subArgs) < 2 {
			fmt.Fprintln(os.Stderr, "usage: opctl secret rm <app> <key>")
			os.Exit(1)
		}
		appName := subArgs[0]
		key := subArgs[1]
		resp, err := client.del("/api/v1/apps/" + appName + "/secrets/" + key)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			printError(resp)
			os.Exit(1)
		}
		fmt.Printf("Secret removed: %s\n", key)

	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n", sub)
		os.Exit(1)
	}
}

func handleLogs(client *Client, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: opctl logs <app> [--tail]")
		os.Exit(1)
	}
	appName := args[0]
	tail := false
	if len(args) > 1 && args[1] == "--tail" {
		tail = true
	}
	path := "/api/v1/apps/" + appName + "/logs?tail="
	if tail {
		path += "true"
	} else {
		path += "false"
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		cancel()
	}()

	req, err := http.NewRequestWithContext(ctx, "GET", client.baseURL+path, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	resp, err := client.http.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		printError(resp)
		os.Exit(1)
	}

	io.Copy(os.Stdout, resp.Body)
}

func handleOperation(client *Client, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: opctl operation <list|inspect>")
		os.Exit(1)
	}
	sub := args[0]
	subArgs := args[1:]

	switch sub {
	case "list":
		if len(subArgs) < 1 {
			fmt.Fprintln(os.Stderr, "usage: opctl operation list <app>")
			os.Exit(1)
		}
		resp, err := client.get("/api/v1/apps/" + subArgs[0] + "/operations")
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		var ops []map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&ops)
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tTYPE\tSTATUS\tCREATED")
		for _, o := range ops {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", o["id"], o["type"], o["status"], o["created_at"])
		}
		w.Flush()

	case "inspect":
		if len(subArgs) < 1 {
			fmt.Fprintln(os.Stderr, "usage: opctl operation inspect <id>")
			os.Exit(1)
		}
		resp, err := client.get("/api/v1/operations/" + subArgs[0])
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			printError(resp)
			os.Exit(1)
		}
		var op map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&op)
		printJSON(op)

	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n", sub)
		os.Exit(1)
	}
}

func handleStatus(client *Client) {
	resp, err := client.get("/api/v1/health")
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime not reachable: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	var status map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&status)
	fmt.Printf("Runtime: %s\n", status["status"])
}

func printError(resp *http.Response) {
	var errResp map[string]string
	json.NewDecoder(resp.Body).Decode(&errResp)
	if msg, ok := errResp["error"]; ok {
		fmt.Fprintf(os.Stderr, "error: %s\n", msg)
	} else {
		fmt.Fprintf(os.Stderr, "error: status %d\n", resp.StatusCode)
	}
}

func printJSON(v interface{}) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.Encode(v)
}
