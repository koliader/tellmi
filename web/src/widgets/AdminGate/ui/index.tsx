"use client";

import { useEffect, type FC, type PropsWithChildren } from "react";
import { useRouter } from "next/navigation";
import { Loader2 } from "lucide-react";
import { useTokenPayload } from "@/src/share/api/useTokenPayload";

type Status = "checking" | "ok" | "redirect-login" | "redirect-home";

export const AdminGate: FC<PropsWithChildren> = ({ children }) => {
  const router = useRouter();
  const { payload, isRead } = useTokenPayload();
  const status: Status = !isRead
    ? "checking"
    : !payload
      ? "redirect-login"
      : payload.role !== "ADMIN"
        ? "redirect-home"
        : "ok";

  useEffect(() => {
    if (status === "redirect-login") {
      router.replace("/auth/login");
    }
    if (status === "redirect-home") {
      router.replace("/");
    }
  }, [status, router]);

  if (status !== "ok") {
    return (
      <div className="flex flex-1 items-center justify-center">
        <Loader2 className="size-6 animate-spin text-muted-foreground" />
      </div>
    );
  }

  return <>{children}</>;
};
