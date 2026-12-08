import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Create an account",
  description: "Join Tellmi and start posting.",
};

import { RegisterPage } from "@/src/screens/Auth/Register";

export default function Register() {
  return (
    <>
      <RegisterPage />
    </>
  );
}
