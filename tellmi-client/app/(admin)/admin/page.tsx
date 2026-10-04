import type { Metadata } from "next";
import { AdminDashboard } from "@/src/screens/Admin/Dashboard/ui";

export const metadata: Metadata = {
  title: {
    absolute: "Admin · Tellmi",
  },
  description: "Manage the Tellmi community.",
};

export default function AdminDashboardPage() {
  return <AdminDashboard />;
}
