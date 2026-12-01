export function topicRows(rows) {
  const groups = new Map();
  for (const decision of rows) {
    const topic = decision.topic || "";
    if (!groups.has(topic)) groups.set(topic, []);
    groups.get(topic).push(decision);
  }
  return [...groups].flatMap(([topic, members]) =>
    members.map((decision, index) => ({
      decision,
      heading:
        index === 0 && (topic || groups.size > 1) ? topic || "Other asks" : "",
    })),
  );
}
