import { getDefaultRun } from "@/lib/data";
import OverviewView from "@/views/OverviewView";

export default function Home() {
  return <OverviewView bundle={getDefaultRun()} base="" />;
}
