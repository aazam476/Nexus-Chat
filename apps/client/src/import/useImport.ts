/**
 * The import screen's state: picking the export, what it holds, and sending
 * it into a new server with progress and a way to stop.
 */
import { useCallback, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { useConnection } from "../connection/ConnectionContext";
import { messengerOf, useMessaging } from "../messaging/MessagingContext";
import { pickExports } from "../platform/files";
import { ImportError, type ImportedWorkspace, type ImportProblem } from "./model";
import { readExport, type PickedFile } from "./read";
import { ImportFailure, runImport, type ImportProgress, type ImportRun } from "./run";

/** Where the import is. */
export type ImportState =
  | { step: "choose"; problem?: ImportProblem | "failed" }
  | { step: "review"; workspace: ImportedWorkspace }
  | { step: "sending"; workspace: ImportedWorkspace; progress: ImportProgress }
  | { step: "done"; serverId: string; stopped: boolean; failed: boolean };

/** The import screen's state and actions. */
export interface Import {
  state: ImportState;
  /** Whether messaging is ready on this device; imports need it. */
  ready: boolean;
  choose: () => void;
  start: (name: string) => void;
  stop: () => void;
}

/** Reads picked files into the review step, or says why they cannot be imported. */
function review(files: PickedFile[]): ImportState {
  try {
    return { step: "review", workspace: readExport(files) };
  } catch (error) {
    return { step: "choose", problem: error instanceof ImportError ? error.problem : "invalid" };
  }
}

/** Runs the import, reporting progress and the outcome through `show`. */
async function send(run: Omit<ImportRun, "onProgress">, show: (state: ImportState) => void): Promise<void> {
  const { workspace, signal } = run;
  try {
    const serverId = await runImport({
      ...run,
      onProgress: (progress) => {
        show({ step: "sending", workspace, progress });
      },
    });
    show({ step: "done", serverId, stopped: signal?.aborted === true, failed: false });
  } catch (error) {
    const serverId = error instanceof ImportFailure ? error.serverId : undefined;
    show(
      serverId === undefined
        ? { step: "choose", problem: "failed" }
        : { step: "done", serverId, stopped: false, failed: true },
    );
  }
}

/** Runs one import at a time. */
export function useImport(): Import {
  const { t } = useTranslation();
  const { client } = useConnection();
  const messenger = messengerOf(useMessaging());
  const [state, setState] = useState<ImportState>({ step: "choose" });
  const stopRef = useRef<AbortController | undefined>(undefined);
  const choose = useCallback(() => {
    void pickExports().then((files) => {
      if (files.length > 0) {
        setState(review(files));
      }
    });
  }, []);
  const start = useCallback(
    (name: string) => {
      if (state.step !== "review" || client === undefined || messenger === undefined) {
        return;
      }
      const workspace = { ...state.workspace, name: name.trim() || state.workspace.name };
      const controller = new AbortController();
      stopRef.current = controller;
      setState({ step: "sending", workspace, progress: { sent: 0, total: 0 } });
      void send(
        {
          client,
          messenger,
          workspace,
          description: t(`import.description.${workspace.source}`),
          signal: controller.signal,
        },
        setState,
      );
    },
    [state, client, messenger, t],
  );
  const stop = useCallback(() => {
    stopRef.current?.abort();
  }, []);
  return { state, ready: messenger !== undefined, choose, start, stop };
}
