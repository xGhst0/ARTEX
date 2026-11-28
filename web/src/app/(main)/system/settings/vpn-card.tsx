"use client";

import * as React from "react";

import { Loader2Icon, PlugZapIcon, PowerOffIcon, RefreshCwIcon, ShieldCheckIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";

// Mirrors the backend vpnStatusDTO (server/vpn_manager.go).
type VpnStatus = {
  active: boolean;
  kind?: string;
  name?: string;
  remote?: string;
  proto?: string;
  port?: number;
  status: string;
  local_ip?: string;
  error?: string;
  started_at?: number;
};

function statusVariant(status: string): "default" | "secondary" | "destructive" | "outline" {
  switch (status) {
    case "connected":
      return "default";
    case "failed":
      return "destructive";
    case "disconnected":
      return "outline";
    default:
      return "secondary";
  }
}

// VpnCard uploads a CTF .ovpn config, connects OpenVPN, and shows live status.
// OpenVPN runs as the ARTEX server process, which needs NET_ADMIN and
// /dev/net/tun (see docs/VPN.md); in Docker add those to the artex service.
export function VpnCard() {
  const [file, setFile] = React.useState<File | null>(null);
  const [allowScripts, setAllowScripts] = React.useState(false);
  const [status, setStatus] = React.useState<VpnStatus>({ active: false, status: "disconnected" });
  const [busy, setBusy] = React.useState(false);
  const inputRef = React.useRef<HTMLInputElement>(null);

  const refresh = React.useCallback(async () => {
    try {
      const res = await fetch("/api/vpn");
      if (!res.ok) return;
      setStatus((await res.json()) as VpnStatus);
    } catch {
      /* transient; next poll retries */
    }
  }, []);

  React.useEffect(() => {
    void refresh();
    const iv = setInterval(() => void refresh(), 3000);
    return () => clearInterval(iv);
  }, [refresh]);

  async function connect() {
    if (!file) {
      toast.error("Choose a .ovpn config first");
      return;
    }
    setBusy(true);
    try {
      const form = new FormData();
      form.append("config", file);
      if (allowScripts) form.append("allow_scripts", "true");
      const res = await fetch("/api/vpn", { method: "POST", body: form });
      if (!res.ok) {
        toast.error((await res.text()) || "Failed to start the VPN");
        return;
      }
      toast.success("Connecting…");
      void refresh();
    } catch (e) {
      toast.error(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function disconnect() {
    const res = await fetch("/api/vpn", { method: "DELETE" });
    if (res.ok) {
      toast.success("Disconnected");
      void refresh();
    } else {
      toast.error("Disconnect failed");
    }
  }

  return (
    <Card className="mb-4 break-inside-avoid md:mb-6">
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <ShieldCheckIcon className="size-4" />
          CTF VPN
        </CardTitle>
        <CardDescription>
          Upload a CTF VPN config — OpenVPN (.ovpn) or WireGuard (.conf), from HackTheBox / TryHackMe / events — to
          connect and reach the target network. Requires the server to run with NET_ADMIN and /dev/net/tun.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="space-y-2">
          <div className="flex items-center gap-2">
            <Badge variant={statusVariant(status.status)}>{status.status}</Badge>
            {status.kind && <span className="text-muted-foreground text-xs uppercase">{status.kind}</span>}
          </div>
          {status.name && <div className="text-sm">Config: {status.name}</div>}
          {status.remote && (
            <div className="text-muted-foreground text-xs">
              Server: {status.remote}
              {status.port ? `:${status.port}` : ""} {status.proto ? `(${status.proto})` : ""}
            </div>
          )}
          {status.local_ip && <div className="text-xs">Tunnel IP: {status.local_ip}</div>}
          {status.error && <div className="text-destructive text-xs">{status.error}</div>}
        </div>

        <div className="space-y-1.5">
          <Label>VPN config (.ovpn or .conf)</Label>
          <input
            ref={inputRef}
            type="file"
            accept=".ovpn,.conf,text/plain"
            onChange={(e) => setFile(e.target.files?.[0] ?? null)}
            className="file:bg-muted file:text-foreground block w-full text-sm file:mr-3 file:rounded file:border-0 file:px-3 file:py-1.5"
          />
        </div>

        <div className="flex items-center justify-between">
          <div>
            <Label>Allow script directives</Label>
            <div className="text-muted-foreground text-xs">
              Only enable for a config you trust — up/down scripts run as root.
            </div>
          </div>
          <Switch checked={allowScripts} onCheckedChange={setAllowScripts} />
        </div>

        <div className="flex items-center gap-2">
          <Button onClick={() => void connect()} disabled={busy || !file}>
            {busy ? <Loader2Icon className="size-4 animate-spin" /> : <PlugZapIcon className="size-4" />}
            Connect
          </Button>
          <Button variant="outline" onClick={() => void disconnect()} disabled={!status.active}>
            <PowerOffIcon className="size-4" />
            Disconnect
          </Button>
          <Button variant="ghost" size="icon" onClick={() => void refresh()} aria-label="Refresh">
            <RefreshCwIcon className="size-4" />
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
