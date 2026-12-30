import { Mic, Settings2, Square } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { CheckboxField } from "@kipit-labs/kipitidy/checkbox-field";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";

import { setSoundsOn, useSoundsOn } from "@/lib/sounds";

import { mediaError, type CallError } from "./call";
import { callError } from "./errors";
import { amongst, loudness, microphone, microphones, pickedMicrophone, pickMicrophone, stop, TALKING, type Microphone } from "./microphone";
import { useCall } from "./useCall";

/** The select's value for the browser's default: it takes no empty one. */
const DEFAULT = "default";

/** Picks this device's microphone and tests it: how loud it is, and how one sounds. A call under way takes the one
 * picked at once. And the switch of the app's sounds on this device. */
export function MicrophonePanel() {
  const { t } = useTranslation();
  const [, call] = useCall();
  const sounds = useSoundsOn();
  const [picked, setPicked] = useState(pickedMicrophone);
  const [devices, setDevices] = useState<Microphone[]>([]);
  const [testing, setTesting] = useState(false);
  const [stream, setStream] = useState<MediaStream>();
  const [hear, setHear] = useState(false);
  const [error, setError] = useState<CallError>();

  // The browser names its microphones once it was allowed one: read again as a test starts, or one is plugged in.
  useEffect(() => {
    let live = true;
    const list = () => void microphones().then((d) => live && setDevices(d), () => {});
    list();
    navigator.mediaDevices?.addEventListener?.("devicechange", list);
    return () => {
      live = false;
      navigator.mediaDevices?.removeEventListener?.("devicechange", list);
    };
  }, [stream]);

  useEffect(() => {
    if (!testing) return;
    let live = true;
    let mic: MediaStream | undefined;
    const failed = (e: unknown) => {
      if (!live) return;
      setError(mediaError(e));
      setTesting(false);
    };
    microphone().then((s) => {
      if (!live) return stop(s);
      mic = s;
      setStream(s);
    }, failed);
    return () => {
      live = false;
      stop(mic);
      setStream(undefined);
    };
  }, [testing, picked]);

  // The one picked is listed even unnamed by the browser; one it knows isn't there any more gives way to the default.
  const list = devices.length || !picked ? devices : [picked];
  const pick = (id: string) => {
    const m = list.find((d) => d.id === id);
    pickMicrophone(m);
    setPicked(m);
    setError(undefined);
    call.changeMicrophone().catch((e: unknown) => setError(mediaError(e)));
  };
  return (
    <div className="space-y-4">
      <FloatingSelect
        label={t("microphone.device")}
        value={amongst(list, picked)?.id ?? DEFAULT}
        onValueChange={pick}
        options={[{ value: DEFAULT, label: t("microphone.default") }, ...list.map((d) => ({ value: d.id, label: d.name }))]}
      />
      <div className="flex items-center gap-3">
        <Button
          variant="outline"
          onClick={() => {
            setError(undefined);
            setTesting(!testing);
          }}
        >
          {testing ? <Square data-icon="inline-start" /> : <Mic data-icon="inline-start" />}
          {t(testing ? "microphone.stop" : "microphone.test")}
        </Button>
        <Meter key={stream?.id} stream={stream} />
      </div>
      <CheckboxField label={t("microphone.hear")} description={t("microphone.hearHint")} checked={hear} onCheckedChange={setHear} />
      {stream && hear && (
        <audio
          autoPlay
          ref={(a) => {
            if (a && a.srcObject !== stream) a.srcObject = stream;
          }}
        />
      )}
      {error && (
        <p role="alert" className="text-sm text-destructive">
          {callError(t, error)}
        </p>
      )}
      <CheckboxField label={t("sounds.title")} description={t("sounds.hint")} checked={sounds} onCheckedChange={setSoundsOn} />
    </div>
  );
}

/** How loud the stream is, live, and whether it was ever loud enough to show as talking in a call. */
function Meter({ stream }: { stream?: MediaStream }) {
  const { t } = useTranslation();
  const bar = useRef<HTMLDivElement>(null);
  const [heard, setHeard] = useState(false);
  useEffect(() => {
    if (!stream) return;
    const ctx = new AudioContext();
    void ctx.resume();
    const analyser = ctx.createAnalyser();
    ctx.createMediaStreamSource(stream).connect(analyser);
    const samples = new Float32Array(analyser.fftSize);
    let frame = 0;
    const draw = () => {
      analyser.getFloatTimeDomainData(samples);
      const l = loudness(samples);
      bar.current?.style.setProperty("width", `${l * 100}%`);
      bar.current?.parentElement?.setAttribute("aria-valuenow", String(Math.round(l * 100)));
      if (l > TALKING) setHeard(true);
      frame = requestAnimationFrame(draw);
    };
    draw();
    return () => {
      cancelAnimationFrame(frame);
      void ctx.close();
    };
  }, [stream]);
  return (
    <div className="min-w-0 flex-1 space-y-1.5">
      <div role="meter" aria-label={t("microphone.level")} aria-valuemin={0} aria-valuemax={100} aria-valuenow={0} className="h-2 overflow-hidden rounded-full bg-muted">
        <div ref={bar} className="h-full w-0 rounded-full bg-success" />
      </div>
      <p role="status" className="text-xs text-muted-foreground">
        {t(!stream ? "microphone.idle" : heard ? "microphone.heard" : "microphone.speak")}
      </p>
    </div>
  );
}

/** Opens the microphone's panel without leaving the page, from the call's controls. */
export function MicrophoneButton({ size }: { size?: "sm" }) {
  const { t } = useTranslation();
  return (
    <ResponsiveSheet>
      <ResponsiveSheetTrigger asChild>
        <Button variant="outline" size={size === "sm" ? "icon-sm" : "icon"} aria-label={t("microphone.title")}>
          <Settings2 />
        </Button>
      </ResponsiveSheetTrigger>
      <ResponsiveSheetContent closeLabel={t("common.close")}>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("microphone.title")}</ResponsiveSheetTitle>
        </ResponsiveSheetHeader>
        <div className="px-4 pb-4">
          <MicrophonePanel />
        </div>
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}
