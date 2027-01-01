import React, { useEffect, useState } from "react";

export function ReviewTimer({ phase }) {
  const [start] = useState(() => performance.now());
  const [elapsed, setElapsed] = useState(0);
  useEffect(() => {
    const timer = setInterval(() => setElapsed(Math.floor((performance.now() - start) / 1000)), 1000);
    return () => clearInterval(timer);
  }, [start]);
  return (
    <section className="reviewTimer">
      <time role="timer">{Math.floor(elapsed / 60)}분 {elapsed % 60}초</time>
      <strong role="status">{phase}</strong>
      <small>승인 전 원본 유지 · 중지 후 다시 검사할 수 있습니다.</small>
    </section>
  );
}
