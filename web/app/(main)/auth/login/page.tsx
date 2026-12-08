import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Sign in",
  description: "Sign in to your Tellmi account.",
};

import { LoginPage } from "@/src/screens/Auth/Login";

export default function Login() {
  return (
    <>
      <LoginPage />
    </>
  );
}
