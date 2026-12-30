export interface Feed {
  filename: string;
  url: string;
  title: string;
  description: string;
}

export interface Post {
  title: string;
  url: string;
  published: Date;
  submillisecond?: number;
  description?: string;
}
