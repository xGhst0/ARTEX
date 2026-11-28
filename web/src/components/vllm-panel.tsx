"use client";

import * as React from "react";

import { Loader2Icon, PlayIcon, RefreshCwIcon, Trash2Icon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";

// Mirrors the backend vllmEntryDTO (server/vllm_manager.go).
type VLLMServer = {
  id: string;
  label: string;
  status: "starting" | "ready" | "failed" | "stopped" | string;
  base_url?: string;
  error?: string;
  profile_id?: number;
  local: boolean;
  model: string;
  started_at: number;
};

function statusVariant(status: string): "default" | "secondary" | "destructive" | "outline" {
  switch (status) {
    case "ready":
      return "default";
    case "failed":
      return "destructive";
    case "stopped":
      return "outline";
    default:
      return "secondary";
  }
}

// VLLMPanel brings up a vLLM OpenAI server on this Linux host or a remote GPU box
// (Vast.ai) over SSH, and registers it as an OpenAI LLM profile. vLLM needs
// Linux + CUDA; it never runs on a Windows control machine.
export function VLLMPanel() {
  const [local, setLocal] = React.useState(false);
  const [ssh, setSsh] = React.useState("");
  const [keyPath, setKeyPath] = React.useState("");
  const [model, setModel] = React.useState("");
  const [apiKey, setApiKey] = React.useState("");
  const [lifecycle, setLifecycle] = React.useState("assisted");
  const [installer, setInstaller] = React.useState("pip");
  const [tensorParallel, setTensorParallel] = React.useState("1");
  const [gpuMem, setGpuMem] = React.useState("");
  const [maxModelLen, setMaxModelLen] = React.useState("");
  const [port, setPort] = React.useState("");
  const [localPort, setLocalPort] = React.useState("");
  const [name, setName] = React.useState("");
  const [servers, setServers] = React.useState<VLLMServer[]>([]);
  const [busy, setBusy] = React.useState(false);

  const refresh = React.useCallback(async () => {
    try {
      const res = await fetch("/api/llm/vllm");
      if (!res.ok) return;
      const data = (await res.json()) as { servers?: VLLMServer[] };
      setServers(data.servers ?? []);
    } catch {
      /* transient; next poll retries */
    }
  }, []);

  React.useEffect(() => {
    void refresh();
    const iv = setInterval(() => void refresh(), 3000);
    return () => clearInterval(iv);
  }, [refresh]);

  async function start() {
    if (!model.trim()) {
      toast.error("Model is required");
      return;
    }
    if (!local && !ssh.trim()) {
      toast.error("SSH connection string is required for a remote box");
      return;
    }
    setBusy(true);
    try {
      const body = {
        local,
        ssh,
        key_path: keyPath,
        model,
        api_key: apiKey,
        lifecycle,
        installer,
        tensor_parallel: Number(tensorParallel) || 0,
        gpu_memory_utilization: Number(gpuMem) || 0,
        max_model_len: Number(maxModelLen) || 0,
        port: Number(port) || 0,
        local_port: Number(localPort) || 0,
        name,
      };
      const res = await fetch("/api/llm/vllm", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      });
      if (!res.ok) {
        toast.error((await res.text()) || "Failed to start bring-up");
        return;
      }
      toast.success("Bring-up started");
      void refresh();
    } catch (e) {
      toast.error(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function stop(id: string) {
    const res = await fetch(`/api/llm/vllm/${id}`, { method: "DELETE" });
    if (res.ok) {
      toast.success("Stopped");
      void refresh();
    } else {
      toast.error("Stop failed");
    }
  }

  return (
    <div className="space-y-6">
      <Card>
        <CardContent className="space-y-4 pt-6">
          <div className="flex items-center justify-between">
            <div>
              <div className="font-medium">Run on a remote GPU box (Vast.ai) over SSH</div>
              <div className="text-muted-foreground text-sm">
                Off = run vLLM on this Linux host. vLLM needs Linux + CUDA.
              </div>
            </div>
            <Switch checked={!local} onCheckedChange={(v) => setLocal(!v)} />
          </div>

          {!local && (
            <div className="grid gap-4 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label>SSH connection string</Label>
                <Input placeholder="ssh -p 46230 root@1.2.3.4" value={ssh} onChange={(e) => setSsh(e.target.value)} />
              </div>
              <div className="space-y-1.5">
                <Label>SSH private-key path (optional)</Label>
                <Input
                  placeholder="~/.ssh/id_rsa — empty uses your ssh-agent"
                  value={keyPath}
                  onChange={(e) => setKeyPath(e.target.value)}
                />
              </div>
            </div>
          )}

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label>Model</Label>
              <Input placeholder="Qwen/Qwen2.5-7B-Instruct" value={model} onChange={(e) => setModel(e.target.value)} />
            </div>
            <div className="space-y-1.5">
              <Label>Profile name (optional)</Label>
              <Input
                placeholder="Derived from the model if empty"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label>Lifecycle</Label>
              <Select value={lifecycle} onValueChange={setLifecycle}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="assisted">Assisted — never installs silently</SelectItem>
                  <SelectItem value="auto">Auto — install vLLM if missing</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <Label>Installer</Label>
              <Select value={installer} onValueChange={setInstaller}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="pip">pip</SelectItem>
                  <SelectItem value="uv">uv</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-3">
            <div className="space-y-1.5">
              <Label>Tensor parallel (GPUs)</Label>
              <Input type="number" value={tensorParallel} onChange={(e) => setTensorParallel(e.target.value)} />
            </div>
            <div className="space-y-1.5">
              <Label>GPU mem utilization</Label>
              <Input
                type="number"
                step="0.05"
                placeholder="0.9"
                value={gpuMem}
                onChange={(e) => setGpuMem(e.target.value)}
              />
            </div>
            <div className="space-y-1.5">
              <Label>Max model len</Label>
              <Input
                type="number"
                placeholder="vLLM default"
                value={maxModelLen}
                onChange={(e) => setMaxModelLen(e.target.value)}
              />
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-3">
            <div className="space-y-1.5">
              <Label>Serve port</Label>
              <Input type="number" placeholder="8000" value={port} onChange={(e) => setPort(e.target.value)} />
            </div>
            {!local && (
              <div className="space-y-1.5">
                <Label>Local tunnel port</Label>
                <Input
                  type="number"
                  placeholder="= serve port"
                  value={localPort}
                  onChange={(e) => setLocalPort(e.target.value)}
                />
              </div>
            )}
            <div className="space-y-1.5">
              <Label>Server API key (optional)</Label>
              <Input value={apiKey} onChange={(e) => setApiKey(e.target.value)} />
            </div>
          </div>

          <div className="flex justify-end">
            <Button onClick={() => void start()} disabled={busy}>
              {busy ? <Loader2Icon className="size-4 animate-spin" /> : <PlayIcon className="size-4" />}
              Bring up &amp; register
            </Button>
          </div>
        </CardContent>
      </Card>

      <div className="space-y-2">
        <div className="flex items-center justify-between">
          <div className="font-medium">vLLM servers</div>
          <Button variant="ghost" size="sm" onClick={() => void refresh()}>
            <RefreshCwIcon className="size-4" />
          </Button>
        </div>
        {servers.length === 0 ? (
          <div className="text-muted-foreground text-sm">No vLLM bring-ups yet.</div>
        ) : (
          servers.map((s) => (
            <Card key={s.id}>
              <CardContent className="flex items-center justify-between gap-4 py-3">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <Badge variant={statusVariant(s.status)}>{s.status}</Badge>
                    <span className="truncate font-medium">{s.label || s.model}</span>
                    <span className="text-muted-foreground text-xs">{s.local ? "local" : "remote"}</span>
                  </div>
                  {s.base_url && <div className="text-muted-foreground truncate text-xs">{s.base_url}</div>}
                  {s.error && <div className="text-destructive truncate text-xs">{s.error}</div>}
                </div>
                <Button variant="outline" size="sm" onClick={() => void stop(s.id)}>
                  <Trash2Icon className="size-4" />
                  Stop
                </Button>
              </CardContent>
            </Card>
          ))
        )}
      </div>
    </div>
  );
}
