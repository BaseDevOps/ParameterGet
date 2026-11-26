package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

const (
	formatExports        = "exports"
	formatDotenv         = "dotenv"
	formatInputParameter = "parameter"
	formatInputJson      = "json"
)

func main() {
	recursivePtr := flag.Bool("recursive", false, "recursively process parameters on path")
	format := flag.String("format", formatExports, "output format")
	formatInput := flag.String("formatInput", formatInputParameter, "input format")
	flag.Parse()
	command := flag.Args()

	if os.Getenv("AWS_ENV_PATH") == "" {
		log.Println("aws-env running locally, without AWS_ENV_PATH")
		if len(command) == 0 {
			return
		}
		execCommand(command)
	}

	switch *format {
	case formatExports, formatDotenv:
	default:
		log.Fatal("Unsupported format option. Must be 'exports' or 'dotenv'")
	}

	client := CreateClient()
	if len(command) > 0 {
		for key, value := range LoadVariables(client, os.Getenv("AWS_ENV_PATH"), *recursivePtr, *formatInput, "") {
			os.Setenv(key, value)
		}
		execCommand(command)
	}

	ExportVariables(client, os.Getenv("AWS_ENV_PATH"), *recursivePtr, *format, *formatInput, "")
}

func LoadVariables(client *ssm.Client, path string, recursive bool, inputFormat string, nextToken string) map[string]string {
	env := map[string]string{}
	loadVariables(client, path, recursive, inputFormat, nextToken, env)
	return env
}

func loadVariables(client *ssm.Client, path string, recursive bool, inputFormat string, nextToken string, env map[string]string) {
	input := &ssm.GetParametersByPathInput{
		Path:           aws.String(path),
		WithDecryption: aws.Bool(true),
		Recursive:      aws.Bool(recursive),
	}
	if nextToken != "" {
		input.NextToken = aws.String(nextToken)
	}

	output, err := client.GetParametersByPath(context.Background(), input)
	if err != nil {
		log.Panic(err)
	}

	for _, element := range output.Parameters {
		name := aws.ToString(element.Name)
		value := aws.ToString(element.Value)
		switch inputFormat {
		case formatInputJson:
			var jsonMap map[string]interface{}
			if err := json.Unmarshal([]byte(value), &jsonMap); err != nil {
				continue
			}
			for key, item := range jsonMap {
				env[key] = fmt.Sprint(item)
			}
		case formatInputParameter:
			key := strings.Replace(strings.Trim(name[len(path):], "/"), "/", "_", -1)
			env[key] = value
		}
	}

	if output.NextToken != nil {
		loadVariables(client, path, recursive, inputFormat, aws.ToString(output.NextToken), env)
	}
}

func execCommand(argv []string) {
	argv = withJavaOpts(argv)
	path, err := exec.LookPath(argv[0])
	if err != nil {
		log.Fatal(err)
	}
	if err := syscall.Exec(path, argv, os.Environ()); err != nil {
		log.Fatal(err)
	}
}

func withJavaOpts(argv []string) []string {
	if len(argv) == 0 || filepath.Base(argv[0]) != "java" {
		return argv
	}
	opts := strings.TrimSpace(os.Getenv("JAVA_OPTS"))
	if opts == "" {
		return argv
	}
	fields := strings.Fields(opts)
	out := make([]string, 0, 1+len(fields)+len(argv)-1)
	out = append(out, argv[0])
	out = append(out, fields...)
	out = append(out, argv[1:]...)
	return out
}

func ExportVariables(client *ssm.Client, path string, recursive bool, format string, inputFormat string, nextToken string) {
	input := &ssm.GetParametersByPathInput{
		Path:           aws.String(path),
		WithDecryption: aws.Bool(true),
		Recursive:      aws.Bool(recursive),
	}

	if nextToken != "" {
		input.NextToken = aws.String(nextToken)
	}

	output, err := client.GetParametersByPath(context.Background(), input)
	if err != nil {
		log.Panic(err)
	}

	for _, element := range output.Parameters {
		name := aws.ToString(element.Name)
		value := aws.ToString(element.Value)
		switch inputFormat {
		case formatInputJson:
			OutputParameterByJsonInputType(format, name, value)
		case formatInputParameter:
			OutputParameter(path, name, value, format)
		}
	}

	if output.NextToken != nil {
		ExportVariables(client, path, recursive, format, inputFormat, aws.ToString(output.NextToken))
	}
}

func OutputParameter(path string, name string, value string, format string) {
	env := strings.Replace(strings.Trim(name[len(path):], "/"), "/", "_", -1)
	value = strings.Replace(value, "\n", "\\n", -1)
	FormatOutput(format, env, value)
}

func OutputParameterByJsonInputType(outputFormat string, path string, value string) {
	var jsonMap map[string]interface{}
	err := json.Unmarshal([]byte(value), &jsonMap)
	if err != nil {
		return
	}

	for key, value := range jsonMap {
		FormatOutput(outputFormat, key, value)
	}
}

func FormatOutput(format string, env string, value interface{}) {
	switch format {
	case formatExports:
		FormatExport(env, value)
	case formatDotenv:
		FormatEnv(env, value)
	}
}

func FormatEnv(env string, value interface{}) (int, error) {
	return fmt.Printf("%s=\"%s\"\n", env, value)
}

func FormatExport(env string, value interface{}) (int, error) {
	return fmt.Printf("export %s=$'%s'\n", env, value)
}

func CreateClient() *ssm.Client {
	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Panic(err)
	}
	return ssm.NewFromConfig(cfg)
}
