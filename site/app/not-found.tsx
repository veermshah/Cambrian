import Link from "next/link";

export default function NotFound() {
  return (
    <section className="wrap section">
      <h1>No such page</h1>
      <p className="section-lede">
        That address is not part of this site. Agents are listed on the <Link href="/leaderboard/">leaderboard</Link>, and
        every published run is on the <Link href="/runs/">runs page</Link>.
      </p>
    </section>
  );
}
