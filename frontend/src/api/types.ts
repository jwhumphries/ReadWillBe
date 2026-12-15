export interface NotificationPlan {
  id: number;
  title: string;
}

export interface NotificationReading {
  id: number;
  date: string;
  content: string;
  plan?: NotificationPlan;
}

export interface NotificationCount {
  count: number;
}

export interface NotificationReadings {
  readings: NotificationReading[];
}
