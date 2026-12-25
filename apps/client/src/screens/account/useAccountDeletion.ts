import type { AccountDeletion, Client } from "@nexus-chat/api-client";
import { useCallback, useEffect, useState } from "react";

import {
  deleteAccount,
  keepAccount,
  scheduledDeletion,
  type AccountResult,
} from "../../account/accountActions";
import { useConnection } from "../../connection/ConnectionContext";

/** A refusal to show: the API's code, and the servers that block a deletion. */
export interface DeletionProblem {
  code: string;
  servers: string[];
}

/** The account's deletion: whether one is scheduled, and the ways to ask for or cancel it. */
export interface AccountDeletionState {
  loading: boolean;
  scheduled?: AccountDeletion;
  busy: boolean;
  problem?: DeletionProblem;
  request: (password: string) => void;
  keep: () => void;
}

function problemOf(result: AccountResult<unknown>): DeletionProblem | undefined {
  return result.ok
    ? undefined
    : { code: result.code, servers: (result.servers ?? []).map((server) => server.name) };
}

/** What one call to the API left: the deletion, if any, and what went wrong. */
type Outcome = AccountResult<AccountDeletion | undefined>;

/** The state the hook keeps, and how a finished call updates it. */
function useDeletionState(): {
  loading: boolean;
  scheduled?: AccountDeletion;
  problem?: DeletionProblem;
  settle: (result: Outcome) => void;
} {
  const [loading, setLoading] = useState(true);
  const [scheduled, setScheduled] = useState<AccountDeletion>();
  const [problem, setProblem] = useState<DeletionProblem>();
  const settle = useCallback((result: Outcome) => {
    setLoading(false);
    setProblem(problemOf(result));
    if (result.ok) {
      setScheduled(result.value);
    }
  }, []);
  return { loading, scheduled, problem, settle };
}

/** Loads and changes the account's scheduled deletion. */
export function useAccountDeletion(): AccountDeletionState {
  const { client } = useConnection();
  const { loading, scheduled, problem, settle } = useDeletionState();
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (client !== undefined) {
      void scheduledDeletion(client).then(settle);
    }
  }, [client, settle]);
  const change = (action: (api: Client) => Promise<Outcome>): void => {
    if (client === undefined) {
      return;
    }
    setBusy(true);
    void action(client).then((result) => {
      setBusy(false);
      settle(result);
    });
  };
  return {
    loading,
    scheduled,
    busy,
    problem,
    request: (password) => {
      change((api) => deleteAccount(api, password));
    },
    keep: () => {
      change(keepAccount);
    },
  };
}
